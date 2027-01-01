package edge

import (
	"context"
	"errors"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// BindService handles client login on the edge node and forwards registration
// to the seed node.
type BindService struct {
	component.Base
	nextEdgeUID int64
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

// Login assigns an edge-local UID and registers the user with TopicService.
func (bs *BindService) Login(_ context.Context, s *session.Session, msg *LoginRequest) (*LoginResponse, error) {
	bs.nextEdgeUID++
	uid := bs.nextEdgeUID
	request := &protocol.NewUserRequest{
		Nickname: msg.Nickname,
		GateUid:  uid,
	}
	if err := s.Notify("TopicService.NewUser", request); err != nil {
		return nil, err
	}
	return &LoginResponse{}, nil
}

// BindChatServer is a placeholder handler demonstrating an unimplemented RPC.
func (bs *BindService) BindChatServer(_ context.Context, _ *session.Session, _ []byte) error {
	return errors.New("not implemented")
}
