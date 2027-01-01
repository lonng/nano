package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/examples/customroute/edge"
	"github.com/nano-ecosystem/nano/examples/customroute/room"
	"github.com/nano-ecosystem/nano/session"
	"github.com/spf13/cobra"
)

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envUint64(key string, fallback uint64) uint64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseUint(v, 10, 64); err == nil {
			return n
		}
	}
	return fallback
}

func main() {
	root := &cobra.Command{
		Use:   "NanoCustomRouteDemo",
		Short: "Nano custom remote routing demo (Seed + Edge + sharded Domain nodes)",
	}
	root.AddCommand(newSeedCmd(), newEdgeCmd(), newChatCmd())

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if err := root.Execute(); err != nil {
		log.Fatalf("Startup server error: %+v", err)
	}
}

func newSeedCmd() *cobra.Command {
	var listen, healthAddr, webAddr string
	cmd := &cobra.Command{
		Use:   "seed",
		Short: "Run the Seed coordinator node",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runSeed(listen, healthAddr, webAddr)
		},
	}
	cmd.Flags().StringVarP(&listen, "listen", "l", envString("NANO_LISTEN", "127.0.0.1:34567"), "Seed gRPC service listen address")
	cmd.Flags().StringVar(&healthAddr, "health-addr", envString("NANO_HEALTH_ADDR", ""), "HTTP health and stats listen address")
	cmd.Flags().StringVar(&webAddr, "web-addr", envString("NANO_WEB_ADDR", ":12345"), "Demo static web UI listen address (empty to disable)")
	return cmd
}

func newEdgeCmd() *cobra.Command {
	var (
		seedAddr, listen, clientAddr, transport, healthAddr string
		nodeID                                              uint64
	)
	cmd := &cobra.Command{
		Use:   "edge",
		Short: "Run an Edge gateway node with custom remote routing",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runEdge(seedAddr, listen, clientAddr, transport, healthAddr, nodeID)
		},
	}
	cmd.Flags().StringVar(&seedAddr, "seed", envString("NANO_SEED", "127.0.0.1:34567"), "Seed node address")
	cmd.Flags().StringVarP(&listen, "listen", "l", envString("NANO_LISTEN", ""), "Edge gRPC service listen address")
	cmd.Flags().StringVar(&clientAddr, "client-addr", envString("NANO_CLIENT_ADDR", ""), "Client listen address")
	cmd.Flags().Uint64Var(&nodeID, "node-id", envUint64("NANO_NODE_ID", 2), "Unique Snowflake node ID")
	cmd.Flags().StringVar(&transport, "transport", envString("NANO_TRANSPORT", "ws"), "Client transport mode: ws, tcp, or hybrid")
	cmd.Flags().StringVar(&healthAddr, "health-addr", envString("NANO_HEALTH_ADDR", ""), "HTTP health and stats listen address")
	return cmd
}

func newChatCmd() *cobra.Command {
	var seedAddr, listen, healthAddr string
	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Run a sharded Chat Domain node",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runChat(seedAddr, listen, healthAddr)
		},
	}
	cmd.Flags().StringVar(&seedAddr, "seed", envString("NANO_SEED", "127.0.0.1:34567"), "Seed node address")
	cmd.Flags().StringVarP(&listen, "listen", "l", envString("NANO_LISTEN", ""), "Chat domain service listen address")
	cmd.Flags().StringVar(&healthAddr, "health-addr", envString("NANO_HEALTH_ADDR", ""), "HTTP health and stats listen address")
	return cmd
}

func srcPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

func runSeed(listen, healthAddr, webAddr string) error {
	if listen == "" {
		return errors.New("seed listen address cannot be empty")
	}

	if webAddr != "" {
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
		nano.WithCodec(codec.JSON()),
		nano.WithDebug(),
	}
	if healthAddr != "" {
		opts = append(opts, nano.WithHealthAddr(healthAddr))
	}
	nano.Listen(listen, opts...)
	return nil
}

func runEdge(seedAddr, listen, clientAddr, transport, healthAddr string, nodeID uint64) error {
	if listen == "" {
		return errors.New("edge listen address cannot be empty")
	}
	if seedAddr == "" {
		return errors.New("seed address cannot be empty")
	}
	if clientAddr == "" {
		return errors.New("client address cannot be empty")
	}

	opts := []nano.Option{
		nano.WithSeedAddr(seedAddr),
		nano.WithClientAddr(clientAddr),
		nano.WithRegistry(edge.Services),
		nano.WithCodec(codec.JSON()),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithDebug(),
		nano.WithRemoteServiceRoute(customRemoteServiceRoute),
		nano.WithNodeID(nodeID),
		nano.WithErrorHandler(func(_ context.Context, s *session.Session, route string, err error) {
			log.Printf("edge handler error route=%s sid=%d err=%v", route, s.ID(), err)
		}),
	}
	switch transport {
	case "tcp":
		// TCP is the default transport.
	case "hybrid":
		opts = append(opts, nano.WithHybridTransport())
	default:
		opts = append(opts, nano.WithWebSocket())
	}
	if healthAddr != "" {
		opts = append(opts, nano.WithHealthAddr(healthAddr))
	}

	nano.Listen(listen, opts...)
	return nil
}

func runChat(seedAddr, listen, healthAddr string) error {
	if listen == "" {
		return errors.New("chat listen address cannot be empty")
	}
	if seedAddr == "" {
		return errors.New("seed address cannot be empty")
	}

	session.Lifetime.OnClosed(room.OnSessionClosed)

	opts := []nano.Option{
		nano.WithSeedAddr(seedAddr),
		nano.WithRegistry(room.Services),
		nano.WithCodec(codec.JSON()),
		nano.WithDebug(),
	}
	if healthAddr != "" {
		opts = append(opts, nano.WithHealthAddr(healthAddr))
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
