package seed

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/examples/cluster/protocol"
	"github.com/nano-ecosystem/nano/session"
)

// User tracks a connected user on the seed node.
type User struct {
	session  *session.Session
	nickname string
	edgeID   int64
	seedID   int64
	balance  int64
	message  int
}

// TopicService manages global user records and message balance on the seed node.
type TopicService struct {
	component.Base
	nextUID int64
	users   map[int64]*User
}

func newTopicService() *TopicService {
	return &TopicService{
		users: make(map[int64]*User),
	}
}

// ExistsMembersResponse lists nicknames of users already in the chat room.
type ExistsMembersResponse struct {
	Members string `json:"members"`
}

// NewUser registers a user on the seed node and forwards them to RoomService.
func (ts *TopicService) NewUser(_ context.Context, s *session.Session, msg *protocol.NewUserRequest) error {
	ts.nextUID++
	uid := ts.nextUID
	if err := s.Bind(uid); err != nil {
		return err
	}

	members := make([]string, 0, len(ts.users))
	for _, u := range ts.users {
		members = append(members, u.nickname)
	}
	if err := s.Push("onMembers", &ExistsMembersResponse{Members: strings.Join(members, ",")}); err != nil {
		return err
	}

	ts.users[uid] = &User{
		session:  s,
		nickname: msg.Nickname,
		edgeID:   msg.GateUid,
		seedID:   uid,
		balance:  1000,
	}

	chatReq := &protocol.JoinRoomRequest{
		Nickname:  msg.Nickname,
		GateUid:   msg.GateUid,
		MasterUid: uid,
	}
	return s.Notify("RoomService.JoinRoom", chatReq)
}

// UserBalanceResponse reports the user's remaining message balance.
type UserBalanceResponse struct {
	CurrentBalance int64 `json:"currentBalance"`
}

// Stats records a sent message for the user and pushes their updated balance.
func (ts *TopicService) Stats(_ context.Context, s *session.Session, msg *protocol.MasterStats) error {
	// Safe without a mutex because Nano dispatches handlers sequentially on the
	// main scheduler goroutine.
	user, found := ts.users[msg.Uid]
	if !found {
		return fmt.Errorf("user not found: %d", msg.Uid)
	}
	user.message++
	user.balance--
	return s.Push("onBalance", &UserBalanceResponse{CurrentBalance: user.balance})
}

func (ts *TopicService) userDisconnected(s *session.Session) {
	delete(ts.users, s.UID())
	log.Println("User session disconnected:", s.UID())
}
