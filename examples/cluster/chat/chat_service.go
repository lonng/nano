package chat

import (
	"context"
	"fmt"
	"log"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// RoomService broadcasts chat messages across connected sessions.
type RoomService struct {
	component.Base
	group *nano.Group
}

func newRoomService() *RoomService {
	return &RoomService{
		group: nano.NewGroup("all-users"),
	}
}

// JoinRoom binds the user's UID and adds the session to the room group.
func (rs *RoomService) JoinRoom(_ context.Context, s *session.Session, msg *protocol.JoinRoomRequest) error {
	if err := s.Bind(msg.MasterUid); err != nil {
		return err
	}
	if err := s.Sync(); err != nil {
		log.Println("Failed to sync session state to edge:", err)
	}

	broadcast := &protocol.NewUserBroadcast{
		Content: fmt.Sprintf("User joined: %v", msg.Nickname),
	}
	if err := rs.group.Broadcast("onNewUser", broadcast); err != nil {
		return err
	}
	return rs.group.Add(s)
}

// SyncMessage represents a chat message broadcast to room members.
type SyncMessage struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// SyncMessage updates user statistics on the seed node and broadcasts the message.
func (rs *RoomService) SyncMessage(_ context.Context, s *session.Session, msg *SyncMessage) error {
	if err := s.Notify("TopicService.Stats", &protocol.MasterStats{Uid: s.UID()}); err != nil {
		return err
	}
	return rs.group.Broadcast("onMessage", msg)
}

func (rs *RoomService) userDisconnected(s *session.Session) {
	if err := rs.group.Leave(s); err != nil {
		log.Println("Failed to remove user from group:", s.UID(), err)
		return
	}
	log.Println("User session disconnected:", s.UID())
}
