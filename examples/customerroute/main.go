package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/examples/customerroute/onegate"
	"github.com/nano-ecosystem/nano/examples/customerroute/tworoom"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
	"github.com/urfave/cli"
)

func main() {
	app := cli.NewApp()
	app.Name = "NanoCustomRouteDemo"
	app.Author = "Lonng"
	app.Email = "heng@lonng.org"
	app.Description = "Nano custom remote routing demo (Seed + Edge + sharded Domain nodes)"
	app.Commands = []cli.Command{
		{
			Name: "seed",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:   "listen,l",
					Usage:  "Seed gRPC service listen address",
					Value:  "127.0.0.1:34567",
					EnvVar: "NANO_LISTEN",
				},
				cli.StringFlag{
					Name:   "health-addr",
					Usage:  "HTTP health and stats listen address",
					Value:  "",
					EnvVar: "NANO_HEALTH_ADDR",
				},
				cli.StringFlag{
					Name:   "web-addr",
					Usage:  "Demo static web UI listen address (empty to disable)",
					Value:  ":12345",
					EnvVar: "NANO_WEB_ADDR",
				},
			},
			Action: runSeed,
		},
		{
			Name: "edge",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:   "seed",
					Usage:  "Seed node address",
					Value:  "127.0.0.1:34567",
					EnvVar: "NANO_SEED",
				},
				cli.StringFlag{
					Name:   "listen,l",
					Usage:  "Edge gRPC service listen address",
					Value:  "",
					EnvVar: "NANO_LISTEN",
				},
				cli.StringFlag{
					Name:   "client-addr",
					Usage:  "Client listen address",
					Value:  "",
					EnvVar: "NANO_CLIENT_ADDR",
				},
				cli.Uint64Flag{
					Name:   "node-id",
					Usage:  "Unique Snowflake node ID",
					Value:  2,
					EnvVar: "NANO_NODE_ID",
				},
				cli.StringFlag{
					Name:   "transport",
					Usage:  "Client transport mode: ws, tcp, or hybrid",
					Value:  "ws",
					EnvVar: "NANO_TRANSPORT",
				},
				cli.StringFlag{
					Name:   "health-addr",
					Usage:  "HTTP health and stats listen address",
					Value:  "",
					EnvVar: "NANO_HEALTH_ADDR",
				},
			},
			Action: runEdge,
		},
		{
			Name: "chat",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:   "seed",
					Usage:  "Seed node address",
					Value:  "127.0.0.1:34567",
					EnvVar: "NANO_SEED",
				},
				cli.StringFlag{
					Name:   "listen,l",
					Usage:  "Chat domain service listen address",
					Value:  "",
					EnvVar: "NANO_LISTEN",
				},
				cli.StringFlag{
					Name:   "health-addr",
					Usage:  "HTTP health and stats listen address",
					Value:  "",
					EnvVar: "NANO_HEALTH_ADDR",
				},
			},
			Action: runChat,
		},
	}
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if err := app.Run(os.Args); err != nil {
		log.Fatalf("Startup server error: %+v", err)
	}
}

func srcPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

func runSeed(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("seed listen address cannot be empty")
	}

	if webAddr := args.String("web-addr"); webAddr != "" {
		webDir := filepath.Join(srcPath(), "onemaster", "web")
		if _, err := os.Stat(webDir); err == nil {
			log.Println("Nano seed node web directory:", webDir)
			mux := http.NewServeMux()
			mux.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir(webDir))))
			srv := &http.Server{
				Addr:              webAddr,
				Handler:           mux,
				ReadHeaderTimeout: 5 * time.Second,
			}
			go func() {
				if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
					log.Printf("Demo web server stopped: %v", err)
				}
			}()
		}
	}

	opts := []nano.Option{
		nano.WithSeed(),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithDebugMode(),
	}
	if addr := args.String("health-addr"); addr != "" {
		opts = append(opts, nano.WithHealthAddr(addr))
	}
	nano.Listen(listen, opts...)
	return nil
}

func runEdge(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("edge listen address cannot be empty")
	}

	seedAddr := args.String("seed")
	if seedAddr == "" {
		return errors.New("seed address cannot be empty")
	}

	clientAddr := args.String("client-addr")
	if clientAddr == "" {
		return errors.New("client address cannot be empty")
	}

	opts := []nano.Option{
		nano.WithSeedAddr(seedAddr),
		nano.WithClientAddr(clientAddr),
		nano.WithComponents(onegate.Services),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithDebugMode(),
		nano.WithRemoteServiceRoute(customRemoteServiceRoute),
		nano.WithNodeID(args.Uint64("node-id")),
		nano.WithErrorHandler(func(s *session.Session, route string, err error) {
			log.Printf("edge handler error route=%s sid=%d err=%v", route, s.ID(), err)
		}),
	}
	switch args.String("transport") {
	case "tcp":
		opts = append(opts, nano.WithWebSocket(false))
	case "hybrid":
		opts = append(opts, nano.WithHybridTransport(true))
	default:
		opts = append(opts, nano.WithWebSocket(true))
	}
	if addr := args.String("health-addr"); addr != "" {
		opts = append(opts, nano.WithHealthAddr(addr))
	}

	nano.Listen(listen, opts...)
	return nil
}

func runChat(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("chat listen address cannot be empty")
	}

	seedAddr := args.String("seed")
	if seedAddr == "" {
		return errors.New("seed address cannot be empty")
	}

	session.Lifetime.OnClosed(tworoom.OnSessionClosed)

	opts := []nano.Option{
		nano.WithSeedAddr(seedAddr),
		nano.WithComponents(tworoom.Services),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithDebugMode(),
	}
	if addr := args.String("health-addr"); addr != "" {
		opts = append(opts, nano.WithHealthAddr(addr))
	}

	nano.Listen(listen, opts...)
	return nil
}

func customRemoteServiceRoute(service string, s *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
	count := int64(len(members))
	if count == 0 {
		return nil
	}
	index := s.UID() % count
	fmt.Printf("custom remote service route: service=%s uid=%d target=%s\n", service, s.UID(), members[index].ServiceAddr)
	return members[index]
}
