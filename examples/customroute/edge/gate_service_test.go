package edge

import (
	"errors"
	"testing"

	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/nanotest"
	"github.com/nano-ecosystem/nano/session"
)

type joinTarget struct {
	*nanotest.NetworkEntity
	route   string
	payload any
	err     error
}

func (j *joinTarget) Notify(route string, v any) error { j.route, j.payload = route, v; return j.err }
func TestLoginJoinsSelectedRoom(t *testing.T) {
	svc := newRegisterService()
	for i := int64(1); i <= 2; i++ {
		peer := &joinTarget{NetworkEntity: nanotest.NewNetworkEntity()}
		s := session.New(peer)
		resp, err := svc.Login(t.Context(), s, &RegisterRequest{Nickname: "A"})
		if err != nil || resp.Code != 0 || s.UID() != i || peer.route != "ChatRoomService.JoinRoom" {
			t.Fatalf("uid %d: %v %v", s.UID(), peer.route, err)
		}
		want := protocol.JoinRoomRequest{Nickname: "A", GateUid: i, MasterUid: i}
		if got := peer.payload.(*protocol.JoinRoomRequest); *got != want {
			t.Fatalf("join: %+v", got)
		}
	}
	failed := &joinTarget{NetworkEntity: nanotest.NewNetworkEntity(), err: errors.New("unreachable")}
	if resp, err := svc.Login(t.Context(), session.New(failed), &RegisterRequest{}); resp != nil || !errors.Is(err, failed.err) {
		t.Fatal("lost notify failure")
	}
}
