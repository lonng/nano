package edge

import (
	"context"
	"fmt"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// RegisterService registers clients on the gate node and forwards them to a
// chat room backend selected by the custom router.
type RegisterService struct {
	component.Base
	nextGateUID int64
}

func newRegisterService() *RegisterService {
	return &RegisterService{}
}

type (
	// RegisterRequest carries the joining client's nickname.
	RegisterRequest struct {
		Nickname string `json:"nickname"`
	}

	// RegisterResponse acknowledges client registration.
	RegisterResponse struct {
		Code int `json:"code"`
	}
)

// Login binds a monotonically increasing UID and joins ChatRoomService.
func (rs *RegisterService) Login(_ context.Context, s *session.Session, msg *RegisterRequest) (*RegisterResponse, error) {
	rs.nextGateUID++
	uid := rs.nextGateUID
	if err := s.Bind(uid); err != nil {
		return nil, err
	}
	fmt.Println("Login uid:", uid)
	chat := &protocol.JoinRoomRequest{
		Nickname:  msg.Nickname,
		GateUid:   uid,
		MasterUid: uid,
	}
	if err := s.Notify("ChatRoomService.JoinRoom", chat); err != nil {
		return nil, err
	}
	return &RegisterResponse{}, nil
}
