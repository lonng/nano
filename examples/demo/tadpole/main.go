package main

import (
	"log"
	"net/http"
	"os"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/demo/tadpole/logic"
	"github.com/nano-ecosystem/nano/serialize/json"
	"github.com/urfave/cli"
)

func main() {
	app := cli.NewApp()
	app.Name = "tadpole"
	app.Author = "Nano Authors"
	app.Version = "0.0.1"
	app.Copyright = "Nano Authors"
	app.Usage = "Real-time multiplayer tadpole demo"
	app.Flags = []cli.Flag{
		cli.StringFlag{
			Name:  "addr",
			Value: ":23456",
			Usage: "Game server listen address",
		},
	}
	app.Action = serve

	if err := app.Run(os.Args); err != nil {
		log.Fatal(err)
	}
}

func serve(ctx *cli.Context) error {
	components := &component.Components{}
	components.Register(logic.NewManager())
	components.Register(logic.NewWorld())

	options := []nano.Option{
		nano.WithIsWebsocket(true),
		nano.WithComponents(components),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
	}

	log.SetFlags(log.LstdFlags | log.Llongfile)
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	nano.Listen(ctx.String("addr"), options...)
	return nil
}
