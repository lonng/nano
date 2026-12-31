package master

import (
	"github.com/lonng/nano/component"
	"github.com/lonng/nano/session"
)

var (
	// Services contains all components registered on the master server.
	Services = &component.Components{}

	topicService = newTopicService()
)

func init() {
	Services.Register(topicService)
}

// OnSessionClosed removes a disconnected user from the master topic service.
func OnSessionClosed(s *session.Session) {
	topicService.userDisconnected(s)
}
