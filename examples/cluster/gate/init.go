package gate

import "github.com/lonng/nano/component"

var (
	// Services contains all components registered on the gate server.
	Services = &component.Components{}

	bindService = newBindService()
)

func init() {
	Services.Register(bindService)
}
