package seed

import (
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/session"
)

var (
	// Services contains all components registered on the seed node.
	Services = component.NewRegistry()

	topicService = newTopicService()
)

func init() {
	Services.Register(topicService)
}

// OnSessionClosed removes a disconnected user from the seed topic service.
func OnSessionClosed(s *session.Session) {
	topicService.userDisconnected(s)
}
