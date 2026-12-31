package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/lonng/nano"
	"github.com/lonng/nano/cluster/clusterpb"
	"github.com/lonng/nano/examples/customerroute/onegate"
	"github.com/lonng/nano/examples/customerroute/tworoom"
	"github.com/lonng/nano/serialize/json"
	"github.com/lonng/nano/session"
	"github.com/urfave/cli"
)

func main() {
	app := cli.NewApp()
	app.Name = "NanoCustomerRouteDemo"
	app.Author = "Lonng"
	app.Email = "heng@lonng.org"
	app.Description = "Nano custom remote routing demo"
	app.Commands = []cli.Command{
		{
			Name: "master",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:  "listen,l",
					Usage: "Master service listen address",
					Value: "127.0.0.1:34567",
				},
			},
			Action: runMaster,
		},
		{
			Name: "gate",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:  "master",
					Usage: "Master server address",
					Value: "127.0.0.1:34567",
				},
				cli.StringFlag{
					Name:  "listen,l",
					Usage: "Gate service listen address",
					Value: "",
				},
				cli.StringFlag{
					Name:  "gate-address",
					Usage: "Client WebSocket listen address",
					Value: "",
				},
			},
			Action: runGate,
		},
		{
			Name: "chat",
			Flags: []cli.Flag{
				cli.StringFlag{
					Name:  "master",
					Usage: "Master server address",
					Value: "127.0.0.1:34567",
				},
				cli.StringFlag{
					Name:  "listen,l",
					Usage: "Chat service listen address",
					Value: "",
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

func runMaster(args *cli.Context) error {
	listen := args.String("listen")
	if listen == "" {
		return errors.New("master listen address cannot be empty")
	}

	webDir := filepath.Join(srcPath(), "onemaster", "web")
	log.Println("Nano master server web directory:", webDir)
	log.Println("Nano master listen address:", listen)
	log.Println("Open http://127.0.0.1:12345/web/ in your browser")

	http.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir(webDir))))
	go func() {
		if err := http.ListenAndServe(":12345", nil); err != nil {
			panic(err)
		}
	}()

	nano.Listen(listen,
		nano.WithMaster(),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithDebugMode(),
	)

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

	log.Println("Gate service listen address:", listen)
	log.Println("Gate client address:", gateAddr)
	log.Println("Master server address:", masterAddr)

	nano.Listen(listen,
		nano.WithAdvertiseAddr(masterAddr),
		nano.WithClientAddr(gateAddr),
		nano.WithComponents(onegate.Services),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithIsWebsocket(true),
		nano.WithWSPath("/nano"),
		nano.WithCheckOriginFunc(func(_ *http.Request) bool { return true }),
		nano.WithDebugMode(),
		nano.WithCustomerRemoteServiceRoute(customRemoteServiceRoute),
		nano.WithNodeId(2),
	)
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

	log.Println("Chat service listen address:", listen)
	log.Println("Master server address:", masterAddr)

	session.Lifetime.OnClosed(tworoom.OnSessionClosed)

	nano.Listen(listen,
		nano.WithAdvertiseAddr(masterAddr),
		nano.WithComponents(tworoom.Services),
		nano.WithSerializer(json.NewSerializer()),
		nano.WithDebugMode(),
	)

	return nil
}

func customRemoteServiceRoute(service string, s *session.Session, members []*clusterpb.MemberInfo) *clusterpb.MemberInfo {
	index := s.UID() % int64(len(members))
	fmt.Printf("routing remote service %s to %v\n", service, members[index])
	return members[index]
}
