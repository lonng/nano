package protocol

// UpdateMessage carries a tadpole's latest position and movement state.
type UpdateMessage struct {
	ID       int     `json:"id"`
	X        float32 `json:"x"`
	Y        float32 `json:"y"`
	Name     string  `json:"name"`
	Momentum float32 `json:"momentum"`
	Angle    float32 `json:"angle"`
}

// EnterWorldResponse notifies a client of its assigned ID upon entering the world.
type EnterWorldResponse struct {
	ID int64 `json:"id"`
}

// LeaveWorldResponse notifies peers that a tadpole left the world.
type LeaveWorldResponse struct {
	ID int64 `json:"id"`
}

// WorldMessage carries a chat message sent in the world.
type WorldMessage struct {
	ID      int64  `json:"id"`
	Message string `json:"message"`
}
