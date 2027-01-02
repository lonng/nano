// Copyright (c) nano Authors. All Rights Reserved.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package nano

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
	"github.com/nano-ecosystem/nano/internal/runtime"
	"github.com/nano-ecosystem/nano/scheduler"
)

// Version is the current release version of Nano.
var Version = "0.12.0"

var app = &struct {
	name    string
	startAt time.Time
}{}

// Listen starts a Nano node bound to addr with the given options and blocks
// until Shutdown is called or a termination signal (SIGINT, SIGQUIT, SIGTERM)
// is received.
//
// When none of WithSeed, WithSeedAddr, WithDiscovery, or WithClientAddr is
// provided, Listen runs in unified mode and accepts client connections on addr.
func Listen(addr string, opts ...Option) {
	release := env.BeginRun()
	if release == nil {
		log.Println("Nano is already running")
		return
	}

	defer release()

	app.name = strings.TrimLeft(filepath.Base(os.Args[0]), "/")
	app.startAt = time.Now()

	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	env.Wd, _ = filepath.Abs(wd)

	opt := cluster.Options{
		Components: component.NewRegistry(),
	}
	for _, option := range opts {
		option(&opt)
	}

	// Default to unified mode when running outside a cluster.
	if !opt.IsSeed && opt.SeedAddr == "" && opt.Discovery == nil && opt.ClientAddr == "" {
		log.Println("Starting Nano node in unified mode")
		opt.ClientAddr = addr
	}

	if opt.RetryInterval == 0 {
		opt.RetryInterval = 3 * time.Second
	}

	node := &cluster.Node{
		Options:     opt,
		ServiceAddr: addr,
	}
	if err := node.Startup(); err != nil {
		log.Fatalf("Node startup failed: %v", err)
		return
	}
	runtime.CurrentNode = node

	switch node.Role() {
	case cluster.RoleUnified:
		if node.IsSeed {
			log.Println(fmt.Sprintf("Started Nano unified node %s (client=%s, service=%s, seed=true)",
				app.name, node.ClientAddr, node.ServiceAddr))
		} else {
			log.Println(fmt.Sprintf("Started Nano unified node %s (client=%s)",
				app.name, node.ClientAddr))
		}
	case cluster.RoleSeed:
		log.Println(fmt.Sprintf("Started Nano seed node %s (service=%s)",
			app.name, node.ServiceAddr))
	case cluster.RoleEdge:
		log.Println(fmt.Sprintf("Started Nano edge node %s (client=%s, service=%s)",
			app.name, node.ClientAddr, node.ServiceAddr))
	default:
		log.Println(fmt.Sprintf("Started Nano domain node %s (service=%s)",
			app.name, node.ServiceAddr))
	}

	sg := make(chan os.Signal, 1)
	signal.Notify(sg, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM)
	defer signal.Stop(sg)

	// Shutdown can be requested during startup. Close must not race ahead
	// of Run and leave a scheduler behind for the next server.
	started := make(chan struct{})
	go scheduler.Run()
	scheduler.Post(func() { close(started) })
	<-started

	select {
	case <-env.Done():
		log.Println("Nano server received shutdown request")
	case s := <-sg:
		Shutdown()
		log.Println("Nano server received signal:", s)
	}

	log.Println("Stopping Nano server...")

	node.Shutdown()
	scheduler.Close()
	runtime.CurrentNode = nil
}

// Shutdown signals a running Nano server started by Listen to stop gracefully.
// Calling Shutdown repeatedly or while no server is running is a no-op.
func Shutdown() {
	env.Shutdown()
}
