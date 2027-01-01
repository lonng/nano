package chat

import (
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

var (
	// Services contains all components registered on the chat server.
	Services = component.NewRegistry()

	roomService = newRoomService()
)

func init() {
	Services.Register(roomService)
}

// OnSessionClosed removes a disconnected user from the chat room.
func OnSessionClosed(s *session.Session) {
	roomService.userDisconnected(s)
}
