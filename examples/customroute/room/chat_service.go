package room

import (
	"context"
	"log"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// ChatRoomService manages a single chat room shard in the custom routing demo.
type ChatRoomService struct {
	component.Base
	group *nano.Group
}

func newChatRoomService() *ChatRoomService {
	return &ChatRoomService{
		group: nano.NewGroup("all-users"),
	}
}

// JoinRoom adds the session to this room shard.
func (rs *ChatRoomService) JoinRoom(_ context.Context, s *session.Session, _ *protocol.JoinRoomRequest) error {
	return rs.group.Add(s)
}

// SyncMessage represents a chat message sent by a room member.
type SyncMessage struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// SyncMessage broadcasts a chat message to all members in this room shard.
func (rs *ChatRoomService) SyncMessage(_ context.Context, _ *session.Session, msg *SyncMessage) error {
	return rs.group.Broadcast("onMessage", msg)
}

func (rs *ChatRoomService) userDisconnected(s *session.Session) {
	if err := rs.group.Leave(s); err != nil {
		log.Println("Failed to remove user from group:", s.UID(), err)
		return
	}
	log.Println("User session disconnected:", s.UID())
}
