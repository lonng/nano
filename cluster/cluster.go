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

package cluster

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/nano-ecosystem/nano/cluster/clusterpb"
	"github.com/nano-ecosystem/nano/internal/env"
	"github.com/nano-ecosystem/nano/internal/log"
)

// cluster manages membership state on a Nano node and implements the
// clusterpb.CoordinatorServer gRPC service when the node is the cluster coordinator.
type cluster struct {
	clusterpb.UnimplementedCoordinatorServer
	currentNode *Node
	rpcClient   *rpcClient

	mu      sync.RWMutex
	members []*Member

	stopOnce sync.Once
	stopCh   chan struct{}
}

func newCluster(currentNode *Node) *cluster {
	c := &cluster{
		currentNode: currentNode,
		stopCh:      make(chan struct{}),
	}
	if currentNode.IsCoordinator {
		c.checkMemberHeartbeat()
	}
	return c
}

func (c *cluster) stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
}

// Register implements clusterpb.CoordinatorServer.
func (c *cluster) Register(_ context.Context, req *clusterpb.RegisterRequest) (*clusterpb.RegisterResponse, error) {
	if req.MemberInfo == nil {
		return nil, ErrInvalidRegisterReq
	}

	// Remove any stale registration for the same service address so a node that
	// crashed without unregistering can rejoin cleanly, then atomically record
	// the new member before releasing the lock so concurrent Register calls
	// observe each other without losing membership notifications.
	c.mu.Lock()
	for i, m := range c.members {
		if m.memberInfo.ServiceAddr == req.MemberInfo.ServiceAddr {
			c.members = append(c.members[:i], c.members[i+1:]...)
			break
		}
	}
	snapshot := make([]*Member, len(c.members))
	copy(snapshot, c.members)
	c.members = append(c.members, &Member{
		isCoordinator:   false,
		memberInfo:      req.MemberInfo,
		lastHeartbeatAt: time.Now(),
	})
	c.mu.Unlock()

	c.currentNode.handler.addRemoteService(req.MemberInfo)

	resp := &clusterpb.RegisterResponse{}
	newMember := &clusterpb.NewMemberRequest{MemberInfo: req.MemberInfo}
	for _, m := range snapshot {
		resp.Members = append(resp.Members, m.memberInfo)
		if m.isCoordinator {
			continue
		}
		pool, err := c.rpcClient.getConnPool(m.memberInfo.ServiceAddr)
		if err != nil {
			log.Println("Failed to get conn pool for peer during Register:", m.memberInfo.ServiceAddr, err)
			continue
		}
		client := clusterpb.NewMemberClient(pool.Get())
		ctx, cancel := rpcContext()
		_, err = client.NewMember(ctx, newMember)
		cancel()
		if err != nil {
			log.Println("Failed to notify peer NewMember during Register:", m.memberInfo.ServiceAddr, err)
			continue
		}
	}

	log.Println("New peer registered to cluster:", req.MemberInfo.ServiceAddr)
	return resp, nil
}

// Unregister implements clusterpb.CoordinatorServer.
func (c *cluster) Unregister(_ context.Context, req *clusterpb.UnregisterRequest) (*clusterpb.UnregisterResponse, error) {
	if req.ServiceAddr == "" {
		return nil, ErrInvalidRegisterReq
	}

	c.mu.RLock()
	var target *Member
	var peers []*Member
	for _, m := range c.members {
		if m.memberInfo.ServiceAddr == req.ServiceAddr {
			copied := *m
			target = &copied
			continue
		}
		if m.MemberInfo().ServiceAddr == c.currentNode.ServiceAddr {
			continue
		}
		peers = append(peers, m)
	}
	c.mu.RUnlock()

	if target == nil {
		return nil, fmt.Errorf("cluster: address %s is not registered", req.ServiceAddr)
	}

	delMember := &clusterpb.DelMemberRequest{ServiceAddr: req.ServiceAddr}
	for _, m := range peers {
		pool, err := c.rpcClient.getConnPool(m.memberInfo.ServiceAddr)
		if err != nil {
			log.Println("Failed to get conn pool for peer during Unregister:", m.memberInfo.ServiceAddr, err)
			continue
		}
		client := clusterpb.NewMemberClient(pool.Get())
		ctx, cancel := rpcContext()
		_, err = client.DelMember(ctx, delMember)
		cancel()
		if err != nil {
			log.Println("Failed to notify peer DelMember during Unregister:", m.memberInfo.ServiceAddr, err)
			continue
		}
	}

	log.Println("Peer unregistered from cluster:", req.ServiceAddr)

	if c.currentNode.UnregisterCallback != nil {
		c.currentNode.UnregisterCallback(*target)
	}

	c.currentNode.handler.delMember(req.ServiceAddr)
	c.delMember(req.ServiceAddr)

	return &clusterpb.UnregisterResponse{}, nil
}

// Heartbeat implements clusterpb.CoordinatorServer.
func (c *cluster) Heartbeat(_ context.Context, req *clusterpb.HeartbeatRequest) (*clusterpb.HeartbeatResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	isHit := false
	for i, m := range c.members {
		if m.MemberInfo().GetServiceAddr() == req.GetMemberInfo().GetServiceAddr() {
			c.members[i].lastHeartbeatAt = time.Now()
			isHit = true
		}
	}
	if !isHit {
		// Re-register a member that sends a heartbeat after the master restarted.
		m := &Member{
			isCoordinator:   false,
			memberInfo:      req.GetMemberInfo(),
			lastHeartbeatAt: time.Now(),
		}
		c.members = append(c.members, m)
		c.currentNode.handler.addRemoteService(req.MemberInfo)
		log.Println("Re-registered peer via heartbeat:", req.MemberInfo.ServiceAddr)
	}
	return &clusterpb.HeartbeatResponse{}, nil
}

func (c *cluster) checkMemberHeartbeat() {
	check := func() {
		c.mu.RLock()
		var expired []string
		for _, m := range c.members {
			if !m.isCoordinator && time.Since(m.lastHeartbeatAt) > 4*env.Heartbeat {
				expired = append(expired, m.MemberInfo().ServiceAddr)
			}
		}
		c.mu.RUnlock()

		for _, addr := range expired {
			ctx, cancel := rpcContext()
			_, err := c.Unregister(ctx, &clusterpb.UnregisterRequest{
				ServiceAddr: addr,
			})
			cancel()
			if err != nil {
				log.Println("Heartbeat unregister failed:", err)
			}
		}
	}

	go func() {
		ticker := time.NewTicker(env.Heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if !c.currentNode.IsCoordinator {
					return
				}
				check()
			case <-c.stopCh:
				return
			}
		}
	}()
}

func (c *cluster) setRPCClient(client *rpcClient) {
	c.rpcClient = client
}

func (c *cluster) initMembers(members []*clusterpb.MemberInfo) {
	c.mu.Lock()
	for _, info := range members {
		c.members = append(c.members, &Member{
			memberInfo: info,
		})
	}
	c.mu.Unlock()
}

func (c *cluster) addMember(info *clusterpb.MemberInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, member := range c.members {
		if member.memberInfo.ServiceAddr == info.ServiceAddr {
			member.memberInfo = info
			return
		}
	}
	c.members = append(c.members, &Member{
		memberInfo: info,
	})
}

func (c *cluster) delMember(addr string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for i, member := range c.members {
		if member.memberInfo.ServiceAddr == addr {
			c.members = append(c.members[:i], c.members[i+1:]...)
			return
		}
	}
}
