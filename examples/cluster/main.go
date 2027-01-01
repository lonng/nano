package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/examples/cluster/chat"
	"github.com/nano-ecosystem/nano/examples/cluster/gate"
	"github.com/nano-ecosystem/nano/examples/cluster/master"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/nano-ecosystem/nano/session"
	"github.com/urfave/cli"
)

func main() {
	app := cli.NewApp()
	app.Name = "NanoClusterDemo"
	app.Author = "Lonng"
	app.Email = "heng@lonng.org"
	app.Description = "Nano distributed cluster demo"
	app.Commands = []cli.Command{
		{
			Name: "master",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:   "listen,l",
					Usage:  "Master service listen address",
					Value:  "127.0.0.1:34567",
					EnvVar: "NANO_LISTEN",
				},
				cli.StringFlag{
					Name:   "label",
					Usage:  "Node label in cluster metadata",
					Value:  "master",
					EnvVar: "NANO_LABEL",
				},
				cli.StringFlag{
					Name:   "health-addr",
					Usage:  "HTTP health and stats listen address (e.g. :18080)",
					Value:  "",
					EnvVar: "NANO_HEALTH_ADDR",
				},
				cli.StringFlag{
					Name:   "web-addr",
					Usage:  "Demo static web UI listen address (empty to disable)",
					Value:  ":12345",
					EnvVar: "NANO_WEB_ADDR",
				},
				cli.StringFlag{
					Name:   "web-dir",
					Usage:  "Directory containing demo static web UI assets",
					Value:  "",
					EnvVar: "NANO_WEB_DIR",
				},
			},
			Action: runMaster,
		},
		{
			Name: "gate",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:   "master",
					Usage:  "Master server address",
					Value:  "127.0.0.1:34567",
					EnvVar: "NANO_MASTER",
				},
				cli.StringFlag{
					Name:   "listen,l",
					Usage:  "Gate service listen address",
					Value:  "",
					EnvVar: "NANO_LISTEN",
				},
				cli.StringFlag{
					Name:   "gate-address",
					Usage:  "Client listen address",
					Value:  "",
					EnvVar: "NANO_CLIENT_ADDR",
				},
				cli.StringFlag{
					Name:   "label",
					Usage:  "Node label in cluster metadata",
					Value:  "gate",
					EnvVar: "NANO_LABEL",
				},
				cli.Uint64Flag{
					Name:   "node-id",
					Usage:  "Unique Snowflake node ID for session ID generation",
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
					Usage:  "HTTP health and stats listen address (e.g. :18081)",
					Value:  "",
					EnvVar: "NANO_HEALTH_ADDR",
				},
				cli.Int64Flag{
					Name:   "max-connections",
					Usage:  "Maximum concurrent client connections (0 = unlimited)",
					Value:  0,
					EnvVar: "NANO_MAX_CONNECTIONS",
				},
				cli.BoolFlag{
					Name:   "single-session",
					Usage:  "Kick older sessions when the same UID binds again",
					EnvVar: "NANO_SINGLE_SESSION",
				},
			},
			Action: runGate,
		},
		{
			Name: "chat",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:   "master",
					Usage:  "Master server address",
					Value:  "127.0.0.1:34567",
					EnvVar: "NANO_MASTER",
				},
				cli.StringFlag{
					Name:   "listen,l",
					Usage:  "Chat service listen address",
					Value:  "",
					EnvVar: "NANO_LISTEN",
				},
				cli.StringFlag{
					Name:   "label",
					Usage:  "Node label in cluster metadata",
					Value:  "chat",
					EnvVar: "NANO_LABEL",
				},
				cli.StringFlag{
					Name:   "health-addr",
					Usage:  "HTTP health and stats listen address (e.g. :18082)",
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

func loggingMiddleware(next pipeline.HandlerFunc) pipeline.HandlerFunc {
	return func(s *session.Session, msg *pipeline.Message) error {
		start := time.Now()
		err := next(s, msg)
		if err != nil {
			log.Printf("route=%s sid=%d uid=%d duration=%s err=%v", msg.Route, s.ID(), s.UID(), time.Since(start), err)
		}
		return err
	}
}

func commonOptions(label, healthAddr string) []nano.Option {
	opts := []nano.Option{
		nano.WithLabel(label),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithDebugMode(),
		nano.WithMiddleware(loggingMiddleware),
		nano.WithErrorHandler(func(s *session.Session, route string, err error) {
			log.Printf("handler error route=%s sid=%d err=%v", route, s.ID(), err)
		}),
	}
	if healthAddr != "" {
		opts = append(opts, nano.WithHealthAddr(healthAddr))
	}
	return opts
}

func runMaster(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("master listen address cannot be empty")
	}

	webAddr := args.String("web-addr")
	webDir := args.String("web-dir")
	if webDir == "" {
		webDir = filepath.Join(srcPath(), "master", "web")
	}
	if webAddr != "" {
		if _, err := os.Stat(webDir); err == nil {
			log.Println("Nano master server web directory:", webDir)
			log.Println("Demo web UI listening on:", webAddr)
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

	session.Lifetime.OnClosed(master.OnSessionClosed)

	opts := append(commonOptions(args.String("label"), args.String("health-addr")),
		nano.WithCoordinator(),
		nano.WithComponents(master.Services),
		nano.WithUnregisterCallback(func(m cluster.Member) {
			log.Println("Member unregistered:", m.String())
		}),
	)
	nano.Listen(listen, opts...)
	return nil
}

func runGate(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("gate listen address cannot be empty")
	}

	masterAddr := args.String("master")
	if masterAddr == "" {
		return errors.New("master address cannot be empty")
	}

	gateAddr := args.String("gate-address")
	if gateAddr == "" {
		return errors.New("gate address cannot be empty")
	}

	opts := append(commonOptions(args.String("label"), args.String("health-addr")),
		nano.WithAdvertiseAddr(masterAddr),
		nano.WithClientAddr(gateAddr),
		nano.WithComponents(gate.Services),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithNodeID(args.Uint64("node-id")),
	)

	switch args.String("transport") {
	case "tcp":
		opts = append(opts, nano.WithWebSocket(false))
	case "hybrid":
		opts = append(opts, nano.WithHybridTransport(true))
	default:
		opts = append(opts, nano.WithWebSocket(true))
	}

	if maxConns := args.Int64("max-connections"); maxConns > 0 {
		opts = append(opts, nano.WithMaxConnections(maxConns))
	}
	if args.Bool("single-session") {
		opts = append(opts, nano.WithSingleSession("duplicate login"))
	}

	nano.Listen(listen, opts...)
	return nil
}

func runChat(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("chat listen address cannot be empty")
	}

	masterAddr := args.String("master")
	if masterAddr == "" {
		return errors.New("master address cannot be empty")
	}

	session.Lifetime.OnClosed(chat.OnSessionClosed)

	opts := append(commonOptions(args.String("label"), args.String("health-addr")),
		nano.WithAdvertiseAddr(masterAddr),
		nano.WithComponents(chat.Services),
	)
	nano.Listen(listen, opts...)
	return nil
}
