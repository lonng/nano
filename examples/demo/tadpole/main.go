package main

import (
	"log"
	"net/http"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/demo/tadpole/logic"
	"github.com/spf13/cobra"
)

func main() {
	var addr string
	cmd := &cobra.Command{
		Use:     "tadpole",
		Version: "0.0.1",
		Short:   "Real-time multiplayer tadpole demo",
		RunE: func(_ *cobra.Command, _ []string) error {
			return serve(addr)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", ":23456", "Game server listen address")

	if err := cmd.Execute(); err != nil {
		log.Fatal(err)
	}
}

func serve(addr string) error {
	components := component.NewRegistry()
	components.Register(logic.NewManager())
	components.Register(logic.NewWorld())

	options := []nano.Option{
		nano.WithWebSocket(),
		nano.WithRegistry(components),
		nano.WithCodec(codec.JSON()),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
	}

	log.SetFlags(log.LstdFlags | log.Llongfile)
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	nano.Listen(addr, options...)
	return nil
}
