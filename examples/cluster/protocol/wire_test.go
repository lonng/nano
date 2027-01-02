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
	checkJSON(t, NewUserBroadcast{Content: "joined"}, `{"content":"joined"}`)
	checkJSON(t, NewUserRequest{Nickname: "n", GateUid: large}, `{"nickname":"n","gateUid":9007199254740993}`)
	checkJSON(t, JoinRoomRequest{Nickname: "n", GateUid: large, MasterUid: large + 1}, `{"nickname":"n","gateUid":9007199254740993,"masterUid":9007199254740994}`)
	checkJSON(t, MasterStats{Uid: large}, `{"uid":9007199254740993}`)
}
