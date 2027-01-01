package room

import (
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

var (
	// Services contains all components registered on the chat room server.
	Services = component.NewRegistry()

	roomService = newChatRoomService()
)

func init() {
	Services.Register(roomService)
}

// OnSessionClosed removes a disconnected user from the chat room shard.
func OnSessionClosed(s *session.Session) {
	roomService.userDisconnected(s)
}
