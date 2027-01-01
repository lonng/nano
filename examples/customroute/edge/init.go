package edge

import "github.com/nano-ecosystem/nano/component"

var (
	// Services contains all components registered on the gate server.
	Services = component.NewRegistry()

	bindService = newRegisterService()
)

func init() {
	Services.Register(bindService)
}
