package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/nano-ecosystem/nano"
	"github.com/nano-ecosystem/nano/codec"
	"github.com/nano-ecosystem/nano/component"
	"github.com/nano-ecosystem/nano/pipeline"
	"github.com/nano-ecosystem/nano/scheduler"
	"github.com/nano-ecosystem/nano/session"
)

type (
	// Room holds the session group for a chat room.
	Room struct {
		group *nano.Group
	}

	// RoomManager manages chat rooms and handles client room requests.
	RoomManager struct {
		component.Base
		timer *scheduler.Timer
		rooms map[int]*Room
	}

	// UserMessage is a chat message sent by a user.
	UserMessage struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}

	// NewUser notifies room members that a new user joined.
	NewUser struct {
		Content string `json:"content"`
	}

	// AllMembers carries the UIDs of all current room members.
	AllMembers struct {
		Members []int64 `json:"members"`
	}

	// JoinResponse is returned to a client after joining a room.
	JoinResponse struct {
		Code   int    `json:"code"`
		Result string `json:"result"`
	}

	stats struct {
		component.Base
		timer         *scheduler.Timer
		outboundBytes int
		inboundBytes  int
	}
)

func (st *stats) outbound(_ context.Context, _ *session.Session, msg *pipeline.Message) error {
	st.outboundBytes += len(msg.Data)
	return nil
}

func (st *stats) inbound(_ context.Context, _ *session.Session, msg *pipeline.Message) error {
	st.inboundBytes += len(msg.Data)
	return nil
}

func (st *stats) AfterInit() {
	st.timer = scheduler.Every(time.Minute, func() {
		log.Printf("Traffic stats: outbound=%d bytes, inbound=%d bytes", st.outboundBytes, st.inboundBytes)
	})
}

const (
	testRoomID = 1
	roomIDKey  = "ROOM_ID"
)

// NewRoomManager returns a new RoomManager component.
func NewRoomManager() *RoomManager {
	return &RoomManager{
		rooms: make(map[int]*Room),
	}
}

// AfterInit registers the session disconnect cleanup hook and periodic room stats timer.
func (mgr *RoomManager) AfterInit() {
	session.Lifetime.OnClosed(func(s *session.Session) {
		if !s.Has(roomIDKey) {
			return
		}
		room := s.Value(roomIDKey).(*Room)
		if err := room.group.Leave(s); err != nil {
			log.Printf("Leave room failed: %v", err)
		}
	})
	mgr.timer = scheduler.Every(time.Minute, func() {
		for roomID, room := range mgr.rooms {
			log.Printf("UserCount: RoomID=%d, Time=%s, Count=%d",
				roomID, time.Now().Format(time.RFC3339), room.group.Count())
		}
	})
}

// Join adds a client session to the demo chat room.
func (mgr *RoomManager) Join(_ context.Context, s *session.Session, _ []byte) (*JoinResponse, error) {
	room, found := mgr.rooms[testRoomID]
	if !found {
		room = &Room{
			group: nano.NewGroup(fmt.Sprintf("room-%d", testRoomID)),
		}
		mgr.rooms[testRoomID] = room
	}

	// Use the session ID as a demo user ID.
	if err := s.Bind(s.ID()); err != nil {
		return nil, err
	}
	s.Set(roomIDKey, room)
	if err := s.Push("onMembers", &AllMembers{Members: room.group.Members()}); err != nil {
		return nil, err
	}
	if err := room.group.Broadcast("onNewUser", &NewUser{Content: fmt.Sprintf("New user: %d", s.ID())}); err != nil {
		return nil, err
	}
	if err := room.group.Add(s); err != nil {
		return nil, err
	}
	return &JoinResponse{Result: "success"}, nil
}

// Message broadcasts a user's chat message to all members of their room.
func (mgr *RoomManager) Message(_ context.Context, s *session.Session, msg *UserMessage) error {
	if !s.Has(roomIDKey) {
		return fmt.Errorf("session has not joined a room")
	}
	room := s.Value(roomIDKey).(*Room)
	return room.group.Broadcast("onMessage", msg)
}

func main() {
	components := component.NewRegistry()
	components.Register(
		NewRoomManager(),
		component.WithName("room"),
		component.WithNameFunc(strings.ToLower),
	)

	pip := pipeline.New()
	st := &stats{}
	pip.Outbound().PushBack(st.outbound)
	pip.Inbound().PushBack(st.inbound)

	log.SetFlags(log.LstdFlags | log.Llongfile)
	http.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.Dir("web"))))

	nano.Listen(":3250",
		nano.WithWebSocket(),
		nano.WithPipeline(pip),
		nano.WithCheckOrigin(func(_ *http.Request) bool { return true }),
		nano.WithWSPath("/nano"),
		nano.WithDebug(),
		nano.WithCodec(codec.JSON()),
		nano.WithRegistry(components),
	)
}
