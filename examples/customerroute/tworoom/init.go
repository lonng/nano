package tworoom

import (
	"github.com/lonng/nano/component"
	"github.com/lonng/nano/session"
)

var (
	// Services contains all components registered on the chat room server.
	Services = &component.Components{}

	roomService = newChatRoomService()
)

func init() {
	Services.Register(roomService)
}

// OnSessionClosed removes a disconnected user from the chat room shard.
func OnSessionClosed(s *session.Session) {
	roomService.userDisconnected(s)
}
