package logic

import (
	"context"
	"log"

	"github.com/google/uuid"
	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/demo/tadpole/logic/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// World manages all tadpoles currently in the shared game world.
type World struct {
	component.Base
	*nano.Group
}

// NewWorld creates a new World component.
func NewWorld() *World {
	return &World{
		Group: nano.NewGroup(uuid.New().String()),
	}
}

// Init registers the session close hook to notify peers when a tadpole leaves.
func (w *World) Init() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		if err := w.Leave(s); err != nil {
			log.Printf("leave world failed: %v", err)
		}
		if err := w.Broadcast("leave", &protocol.LeaveWorldResponse{ID: s.ID()}); err != nil {
			log.Printf("broadcast leave failed: %v", err)
		}
		log.Printf("session count: %d", w.Count())
	})
}

// Enter adds a newly connected guest to the world.
func (w *World) Enter(_ context.Context, s *session.Session, _ []byte) (*protocol.EnterWorldResponse, error) {
	if err := w.Add(s); err != nil {
		return nil, err
	}
	log.Printf("session count: %d", w.Count())
	return &protocol.EnterWorldResponse{ID: s.ID()}, nil
}

// Update broadcasts a tadpole's updated position to all peers.
func (w *World) Update(_ context.Context, _ *session.Session, msg []byte) error {
	return w.Broadcast("update", msg)
}

// Message broadcasts a chat message to all peers in the world.
func (w *World) Message(_ context.Context, s *session.Session, msg *protocol.WorldMessage) error {
	msg.ID = s.ID()
	return w.Broadcast("message", msg)
}
