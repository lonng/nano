package logic

import (
	"context"
	"log"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/demo/tadpole/logic/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// Manager handles guest authentication for the tadpole demo.
type Manager struct {
	component.Base
}

// NewManager creates a new Manager component.
func NewManager() *Manager {
	return &Manager{}
}

// Login binds the guest's session ID as its UID and acknowledges login.
func (m *Manager) Login(_ context.Context, s *session.Session, msg *protocol.JoyLoginRequest) (*protocol.LoginResponse, error) {
	log.Println(msg)
	id := s.ID()
	if err := s.Bind(id); err != nil {
		return nil, err
	}
	return &protocol.LoginResponse{
		Status: protocol.LoginStatusSucc,
		ID:     id,
	}, nil
}
