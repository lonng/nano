package edge

import "github.com/nano-ecosystem/nano/component"

var (
	// Services contains all components registered on the edge node.
	Services = &component.Components{}

	bindService = newBindService()
)

func init() {
	Services.Register(bindService)
}
