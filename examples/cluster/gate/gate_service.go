package gate

import (
	"errors"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// BindService handles client login on the gate node and forwards registration
// to the master node.
type BindService struct {
	component.Base
	nextGateUID int64
}

func newBindService() *BindService {
	return &BindService{}
}

type (
	// LoginRequest is sent by clients to authenticate with a nickname.
	LoginRequest struct {
		Nickname string `json:"nickname"`
	}

	// LoginResponse acknowledges client login.
	LoginResponse struct {
		Code int `json:"code"`
	}
)

// Login assigns a gate-local UID and registers the user with TopicService.
func (bs *BindService) Login(s *session.Session, msg *LoginRequest) error {
	bs.nextGateUID++
	uid := bs.nextGateUID
	request := &protocol.NewUserRequest{
		Nickname: msg.Nickname,
		GateUid:  uid,
	}
	if err := s.RPC("TopicService.NewUser", request); err != nil {
		return err
	}
	return s.Response(&LoginResponse{})
}

// BindChatServer is a placeholder handler demonstrating an unimplemented RPC.
func (bs *BindService) BindChatServer(_ *session.Session, _ []byte) error {
	return errors.New("not implemented")
}
