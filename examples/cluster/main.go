package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/examples/cluster/chat"
	"github.com/nano-ecosystem/nano/examples/cluster/edge"
	"github.com/nano-ecosystem/nano/examples/cluster/seed"
	"github.com/nano-ecosystem/nano/pipeline"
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

func envInt64(key string, fallback int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func main() {
	root := &cobra.Command{
		Use:   "NanoClusterDemo",
		Short: "Nano distributed cluster demo (Seed + Edge + Domain)",
	}
	root.AddCommand(newSeedCmd(), newEdgeCmd(), newChatCmd())

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	if err := root.Execute(); err != nil {
		log.Fatalf("Startup server error: %+v", err)
	}
}

func newSeedCmd() *cobra.Command {
	var listen, label, healthAddr, webAddr, webDir string
	cmd := &cobra.Command{
		Use:   "seed",
		Short: "Run the Seed coordinator node",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runSeed(listen, label, healthAddr, webAddr, webDir)
		},
	}
	cmd.Flags().StringVarP(&listen, "listen", "l", envString("NANO_LISTEN", "127.0.0.1:34567"), "Seed gRPC service listen address")
	cmd.Flags().StringVar(&label, "label", envString("NANO_LABEL", "seed"), "Node label in cluster metadata")
	cmd.Flags().StringVar(&healthAddr, "health-addr", envString("NANO_HEALTH_ADDR", ""), "HTTP health and stats listen address (e.g. :18080)")
	cmd.Flags().StringVar(&webAddr, "web-addr", envString("NANO_WEB_ADDR", ":12345"), "Demo static web UI listen address (empty to disable)")
	cmd.Flags().StringVar(&webDir, "web-dir", envString("NANO_WEB_DIR", ""), "Directory containing demo static web UI assets")
	return cmd
}

func newEdgeCmd() *cobra.Command {
	var (
		seedAddr, listen, clientAddr, label, transport, healthAddr string
		nodeID                                                     uint64
		maxConns                                                   int64
		singleSession                                              bool
	)
	cmd := &cobra.Command{
		Use:   "edge",
		Short: "Run an Edge client gateway node",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runEdge(seedAddr, listen, clientAddr, label, transport, healthAddr, nodeID, maxConns, singleSession)
		},
	}
	cmd.Flags().StringVar(&seedAddr, "seed", envString("NANO_SEED", "127.0.0.1:34567"), "Seed node address")
	cmd.Flags().StringVarP(&listen, "listen", "l", envString("NANO_LISTEN", ""), "Edge gRPC service listen address")
	cmd.Flags().StringVar(&clientAddr, "client-addr", envString("NANO_CLIENT_ADDR", ""), "Client listen address")
	cmd.Flags().StringVar(&label, "label", envString("NANO_LABEL", "edge"), "Node label in cluster metadata")
	cmd.Flags().Uint64Var(&nodeID, "node-id", envUint64("NANO_NODE_ID", 2), "Unique Snowflake node ID for session ID generation")
	cmd.Flags().StringVar(&transport, "transport", envString("NANO_TRANSPORT", "ws"), "Client transport mode: ws, tcp, or hybrid")
	cmd.Flags().StringVar(&healthAddr, "health-addr", envString("NANO_HEALTH_ADDR", ""), "HTTP health and stats listen address (e.g. :18081)")
	cmd.Flags().Int64Var(&maxConns, "max-connections", envInt64("NANO_MAX_CONNECTIONS", 0), "Maximum concurrent client connections (0 = unlimited)")
	cmd.Flags().BoolVar(&singleSession, "single-session", envBool("NANO_SINGLE_SESSION", false), "Kick older sessions when the same UID binds again")
	return cmd
}

func newChatCmd() *cobra.Command {
	var seedAddr, listen, label, healthAddr string
	cmd := &cobra.Command{
		Use:   "chat",
		Short: "Run a Chat Domain node",
		RunE: func(_ *cobra.Command, _ []string) error {
			return runChat(seedAddr, listen, label, healthAddr)
		},
	}
	cmd.Flags().StringVar(&seedAddr, "seed", envString("NANO_SEED", "127.0.0.1:34567"), "Seed node address")
	cmd.Flags().StringVarP(&listen, "listen", "l", envString("NANO_LISTEN", ""), "Chat domain service listen address")
	cmd.Flags().StringVar(&label, "label", envString("NANO_LABEL", "chat"), "Node label in cluster metadata")
	cmd.Flags().StringVar(&healthAddr, "health-addr", envString("NANO_HEALTH_ADDR", ""), "HTTP health and stats listen address (e.g. :18082)")
	return cmd
}

func srcPath() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

func loggingMiddleware(next pipeline.HandlerFunc) pipeline.HandlerFunc {
	return func(ctx context.Context, s *session.Session, msg *pipeline.Message) error {
		start := time.Now()
		err := next(ctx, s, msg)
		if err != nil {
			log.Printf("route=%s sid=%d uid=%d duration=%s err=%v", msg.Route, s.ID(), s.UID(), time.Since(start), err)
		}
		return err
	}
}

func commonOptions(label, healthAddr string) []nano.Option {
	opts := []nano.Option{
		nano.WithLabel(label),
		nano.WithCodec(codec.JSON()),
		nano.WithDebug(),
		nano.WithMiddleware(loggingMiddleware),
		nano.WithErrorHandler(func(_ context.Context, s *session.Session, route string, err error) {
			log.Printf("handler error route=%s sid=%d err=%v", route, s.ID(), err)
		}),
	}
	if healthAddr != "" {
		opts = append(opts, nano.WithHealthAddr(healthAddr))
	}
	return opts
}

func runSeed(listen, label, healthAddr, webAddr, webDir string) error {
	if listen == "" {
		return errors.New("seed listen address cannot be empty")
	}

	if webDir == "" {
		webDir = filepath.Join(srcPath(), "seed", "web")
	}
	if webAddr != "" {
		if _, err := os.Stat(webDir); err == nil {
			log.Println("Nano seed node web directory:", webDir)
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

	session.Lifetime.OnClosed(seed.OnSessionClosed)

	opts := append(commonOptions(label, healthAddr),
		nano.WithSeed(),
		nano.WithRegistry(seed.Services),
		nano.WithOnMemberRemoved(func(m cluster.Member) {
			log.Println("Member unregistered:", m.String())
		}),
	)
	nano.Listen(listen, opts...)
	return nil
}

func runEdge(seedAddr, listen, clientAddr, label, transport, healthAddr string, nodeID uint64, maxConns int64, singleSession bool) error {
	if listen == "" {
		return errors.New("edge listen address cannot be empty")
	}
	if seedAddr == "" {
		return errors.New("seed address cannot be empty")
	}
	if clientAddr == "" {
		return errors.New("client address cannot be empty")
	}

	opts := append(commonOptions(label, healthAddr),
		nano.WithSeedAddr(seedAddr),
		nano.WithClientAddr(clientAddr),
		nano.WithRegistry(edge.Services),
		nano.WithWSPath("/nano"),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithNodeID(nodeID),
	)

	switch transport {
	case "tcp":
		// TCP is the default transport.
	case "hybrid":
		opts = append(opts, nano.WithHybridTransport())
	default:
		opts = append(opts, nano.WithWebSocket())
	}

	if maxConns > 0 {
		opts = append(opts, nano.WithMaxConnections(maxConns))
	}
	if singleSession {
		opts = append(opts, nano.WithSingleSession("duplicate login"))
	}

	nano.Listen(listen, opts...)
	return nil
}

func runChat(seedAddr, listen, label, healthAddr string) error {
	if listen == "" {
		return errors.New("chat listen address cannot be empty")
	}
	if seedAddr == "" {
		return errors.New("seed address cannot be empty")
	}

	session.Lifetime.OnClosed(chat.OnSessionClosed)

	opts := append(commonOptions(label, healthAddr),
		nano.WithSeedAddr(seedAddr),
		nano.WithRegistry(chat.Services),
	)
	nano.Listen(listen, opts...)
	return nil
}
