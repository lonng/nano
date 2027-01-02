package protocol

import (
	"encoding/json"
	"testing"
)

// Decode into the actual DTO rather than map[string]any so IDs above
// JavaScript's safe integer range cannot silently round through float64.
func checkJSON[T comparable](t *testing.T, want T, wire string) {
	t.Helper()
	b, err := json.Marshal(want)
	if err != nil || string(b) != wire {
		t.Fatalf("%T: got %s, want %s (%v)", want, b, wire, err)
	}
	var got T
	if err := json.Unmarshal([]byte(wire), &got); err != nil || got != want {
		t.Fatalf("%T: got %+v (%v)", want, got, err)
	}
	if err := json.Unmarshal(b[:len(b)-1], &got); err == nil {
		t.Fatalf("%T: accepted truncated JSON", want)
	}
}
func TestProtocolJSON(t *testing.T) {
	const large = 1<<53 + 1
	checkJSON(t, EmptyMessage, `{}`)
	checkJSON(t, JoyLoginRequest{Username: "p", Cipher: "token", Timestamp: 7}, `{"username":"p","cipher":"token","timestamp":7}`)
	checkJSON(t, LoginResponse{Status: LoginStatusSucc, ID: large}, `{"status":1,"id":9007199254740993,"error":""}`)
	checkJSON(t, LoginResponse{Status: LoginStatusFail, Error: "denied"}, `{"status":2,"id":0,"error":"denied"}`)
	checkJSON(t, EnterWorldResponse{ID: large}, `{"id":9007199254740993}`)
	checkJSON(t, LeaveWorldResponse{ID: large}, `{"id":9007199254740993}`)
	checkJSON(t, WorldMessage{ID: large, Message: "hi"}, `{"id":9007199254740993,"message":"hi"}`)
	checkJSON(t, UpdateMessage{ID: 12345, X: 1.25, Y: -2, Name: "p", Momentum: 3.5, Angle: 4}, `{"id":12345,"x":1.25,"y":-2,"name":"p","momentum":3.5,"angle":4}`)
}
