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

//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nano-ecosystem/nano/cluster"
	"github.com/nano-ecosystem/nano/tests/e2e/client"
)

func TestConcurrencyStressAndZeroLeaks(t *testing.T) {
	gate1TCP := envOr("E2E_GATE1_TCP", "127.0.0.1:24591")
	gate1WS := envOr("E2E_GATE1_WS", "ws://127.0.0.1:24591/nano")
	gate2TCP := envOr("E2E_GATE2_TCP", "127.0.0.1:24592")
	gate2WS := envOr("E2E_GATE2_WS", "ws://127.0.0.1:24592/nano")
	masterHealth := envOr("E2E_MASTER_HEALTH", "http://127.0.0.1:18080")
	gate1Health := envOr("E2E_GATE1_HEALTH", "http://127.0.0.1:18081")
	gate2Health := envOr("E2E_GATE2_HEALTH", "http://127.0.0.1:18082")
	room1Health := envOr("E2E_ROOM1_HEALTH", "http://127.0.0.1:18083")
	room2Health := envOr("E2E_ROOM2_HEALTH", "http://127.0.0.1:18084")
	chatHealth := envOr("E2E_CHAT_HEALTH", "http://127.0.0.1:18085")

	allNodes := []string{masterHealth, gate1Health, gate2Health, room1Health, room2Health, chatHealth}
	for _, url := range allNodes {
		assertHealthy(t, url)
	}

	waitStats(t, masterHealth, 15*time.Second, "master clusterMembers==6", func(s cluster.StatsSnapshot) bool {
		return s.ClusterMembers == 6
	})
	for _, gURL := range []string{gate1Health, gate2Health} {
		waitStats(t, gURL, 15*time.Second, "gate discovers room and chat", func(s cluster.StatsSnapshot) bool {
			return hasService(s.RemoteServices, "room") && hasService(s.RemoteServices, "chat")
		})
	}
	waitStats(t, chatHealth, 15*time.Second, "chat discovers room", func(s cluster.StatsSnapshot) bool {
		return hasService(s.RemoteServices, "room")
	})

	dialWorker := func(ctx context.Context, idx int) (*client.Client, error) {
		switch idx % 4 {
		case 0:
			return client.DialTCP(ctx, gate1TCP)
		case 1:
			return client.DialWS(ctx, gate1WS)
		case 2:
			return client.DialTCP(ctx, gate2TCP)
		default:
			return client.DialWS(ctx, gate2WS)
		}
	}

	t.Run("HighConcurrencyMixedWorkloadWithPanics", func(t *testing.T) {
		const workers = 48
		const rounds = 4

		var (
			wg        sync.WaitGroup
			sidMu     sync.Mutex
			seenSIDs  = make(map[int64]int, workers)
			errMu     sync.Mutex
			errs      []error
			pushCount atomic.Int64
		)

		recordErr := func(err error) {
			errMu.Lock()
			errs = append(errs, err)
			errMu.Unlock()
		}

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
				defer cancel()

				c, err := dialWorker(ctx, idx)
				if err != nil {
					recordErr(fmt.Errorf("worker %d dial: %w", idx, err))
					return
				}
				defer func() { _ = c.Close() }()

				c.On("onRoomMsg", func(_ []byte) {
					pushCount.Add(1)
				})

				uid := int64(10000 + idx)
				var id identityResp
				if err := c.Request(ctx, "gate.Login", &loginReq{UID: uid, Tag: "stress"}, &id); err != nil {
					recordErr(fmt.Errorf("worker %d login: %w", idx, err))
					return
				}
				if id.SID == 0 {
					recordErr(fmt.Errorf("worker %d got zero SID", idx))
					return
				}
				sidMu.Lock()
				if prev, dup := seenSIDs[id.SID]; dup {
					recordErr(fmt.Errorf("duplicate SID %d for workers %d and %d", id.SID, prev, idx))
				}
				seenSIDs[id.SID] = idx
				sidMu.Unlock()

				roomName := fmt.Sprintf("stress-shard-%d", uid%2)
				var joined joinResp
				if err := c.Request(ctx, "room.Join", &joinReq{Room: roomName, UID: uid}, &joined); err != nil {
					recordErr(fmt.Errorf("worker %d join: %w", idx, err))
					return
				}

				for r := 0; r < rounds; r++ {
					var echo echoResp
					if err := c.Request(ctx, "gate.Echo", &echoReq{Text: fmt.Sprintf("w%d-r%d", idx, r)}, &echo); err != nil {
						recordErr(fmt.Errorf("worker %d round %d echo: %w", idx, r, err))
						return
					}

					var comp computeResp
					if err := c.Request(ctx, "gate.CallRoom", &echoReq{Text: "call"}, &comp); err != nil {
						recordErr(fmt.Errorf("worker %d round %d CallRoom: %w", idx, r, err))
						return
					}

					var chatComp computeResp
					if err := c.Request(ctx, "chat.CallRoom", &echoReq{Text: "chat-call"}, &chatComp); err != nil {
						recordErr(fmt.Errorf("worker %d round %d chat.CallRoom: %w", idx, r, err))
						return
					}

					var seq serialIncResp
					if err := c.Request(ctx, "room.SerialInc", &serialIncReq{
						Key: fmt.Sprintf("stress-key-%d", idx%8),
					}, &seq); err != nil {
						recordErr(fmt.Errorf("worker %d round %d SerialInc: %w", idx, r, err))
						return
					}

					if idx%4 == 0 && r == 1 {
						var bResp broadcastResp
						if err := c.Request(ctx, "room.Broadcast", &broadcastReq{
							Room: roomName,
							Text: fmt.Sprintf("bcast-%d", idx),
						}, &bResp); err != nil {
							recordErr(fmt.Errorf("worker %d broadcast: %w", idx, err))
							return
						}
					}

					// Inject concurrent handler errors and panics alongside healthy traffic.
					if idx%6 == 0 && r == 2 {
						var errResp errorResp
						if err := c.Request(ctx, "gate.Fail", &echoReq{}, &errResp); err != nil {
							recordErr(fmt.Errorf("worker %d gate.Fail: %w", idx, err))
							return
						}
						if err := c.Notify("gate.Panic", &echoReq{}); err != nil {
							recordErr(fmt.Errorf("worker %d gate.Panic: %w", idx, err))
							return
						}
						var afterPanic echoResp
						if err := c.Request(ctx, "gate.Echo", &echoReq{Text: "post-panic"}, &afterPanic); err != nil {
							recordErr(fmt.Errorf("worker %d post-panic echo: %w", idx, err))
							return
						}
					}
				}
			}(i)
		}
		wg.Wait()

		if len(errs) > 0 {
			t.Fatalf("stress workload encountered %d errors; first 5: %v", len(errs), errs[:min(len(errs), 5)])
		}
		if pushCount.Load() == 0 {
			t.Fatalf("expected broadcast pushes to be delivered under concurrent load")
		}
	})

	t.Run("RapidConnectAndDisconnectChurn", func(t *testing.T) {
		const waves = 3
		const perWave = 20

		for wave := 0; wave < waves; wave++ {
			var (
				wg    sync.WaitGroup
				errMu sync.Mutex
				errs  []error
			)
			for i := 0; i < perWave; i++ {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					defer cancel()

					c, err := dialWorker(ctx, wave*perWave+idx)
					if err != nil {
						errMu.Lock()
						errs = append(errs, err)
						errMu.Unlock()
						return
					}
					defer func() { _ = c.Close() }()

					uid := int64(20000 + wave*100 + idx)
					var id identityResp
					if err := c.Request(ctx, "gate.Login", &loginReq{UID: uid}, &id); err != nil {
						errMu.Lock()
						errs = append(errs, err)
						errMu.Unlock()
						return
					}
					var comp computeResp
					if err := c.Request(ctx, "room.Compute", &echoReq{Text: "churn"}, &comp); err != nil {
						errMu.Lock()
						errs = append(errs, err)
						errMu.Unlock()
						return
					}
					var info identityResp
					if err := c.Request(ctx, "chat.Info", &echoReq{}, &info); err != nil {
						errMu.Lock()
						errs = append(errs, err)
						errMu.Unlock()
					}
				}(i)
			}
			wg.Wait()
			if len(errs) > 0 {
				t.Fatalf("churn wave %d encountered %d errors; first 5: %v", wave, len(errs), errs[:min(len(errs), 5)])
			}
		}
	})

	// Verify zero crashes and complete session/connection cleanup across every node in the cluster.
	for _, url := range allNodes {
		assertHealthy(t, url)
	}
	waitStats(t, masterHealth, 10*time.Second, "master retains all 6 cluster members", func(s cluster.StatsSnapshot) bool {
		return s.ClusterMembers == 6
	})
	for _, gURL := range []string{gate1Health, gate2Health} {
		waitStats(t, gURL, 15*time.Second, "gate zero leaks after stress", func(s cluster.StatsSnapshot) bool {
			return s.Connections == 0 && s.ActiveSessions == 0 && s.SchedulerQueueDepth == 0
		})
	}
	for _, bURL := range []string{room1Health, room2Health, chatHealth} {
		waitStats(t, bURL, 15*time.Second, "backend zero active sessions after stress", func(s cluster.StatsSnapshot) bool {
			return s.ActiveSessions == 0 && s.SchedulerQueueDepth == 0
		})
	}
}
