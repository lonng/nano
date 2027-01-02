package clusterpb_test

import (
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	pb "github.com/nano-ecosystem/nano/cluster/clusterpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Keep the field-number contract independent of regenerated Go tags.
// Each position in names is a field number, starting at one.
func TestWireContracts(t *testing.T) {
	m := &pb.MemberInfo{Label: "edge", ServiceAddr: "edge:123", Services: []string{"room", "chat"}}
	const sid = 1<<54 + 1
	data := []byte{0, 0xff, 1}
	for _, tc := range []struct {
		msg   proto.Message
		names string
	}{
		{m, "label serviceAddr services"},
		{&pb.RegisterRequest{MemberInfo: m}, "memberInfo"},
		{&pb.RegisterResponse{Members: []*pb.MemberInfo{m}}, "members"},
		{&pb.UnregisterRequest{ServiceAddr: m.ServiceAddr}, "serviceAddr"},
		{&pb.UnregisterResponse{}, ""},
		{&pb.HeartbeatRequest{MemberInfo: m}, "memberInfo"},
		{&pb.HeartbeatResponse{}, ""},
		{&pb.RequestMessage{EdgeAddr: m.ServiceAddr, SessionId: sid, Id: 1<<63 + 9, Route: "room.join", Data: data, Uid: 44, RemoteAddr: "[::1]:8"}, "edgeAddr sessionId id route data uid remoteAddr"},
		{&pb.NotifyMessage{EdgeAddr: m.ServiceAddr, SessionId: sid, Route: "room.leave", Data: data, Uid: 44, RemoteAddr: "[::1]:8"}, "edgeAddr sessionId route data uid remoteAddr"},
		{&pb.ResponseMessage{SessionId: sid, Id: 17, Data: data}, "sessionId id data"},
		{&pb.PushMessage{SessionId: sid, Route: "event", Data: data}, "sessionId route data"},
		{&pb.BatchPushMessage{SessionIds: []int64{sid, 18}, Route: "event", Data: data}, "sessionIds route data"},
		{&pb.BatchPushResponse{FailedSessionIds: []int64{sid, 18}}, "failedSessionIds"},
		{&pb.MemberHandleResponse{}, ""},
		{&pb.CallResponse{Data: data, Error: "denied"}, "data error"},
		{&pb.NewMemberRequest{MemberInfo: m}, "memberInfo"},
		{&pb.NewMemberResponse{}, ""},
		{&pb.DelMemberRequest{ServiceAddr: m.ServiceAddr}, "serviceAddr"},
		{&pb.DelMemberResponse{}, ""},
		{&pb.SessionClosedRequest{SessionId: sid}, "sessionId"},
		{&pb.SessionClosedResponse{}, ""},
		{&pb.CloseSessionRequest{SessionId: sid, Reason: "replaced", Kick: true}, "sessionId reason kick"},
		{&pb.CloseSessionResponse{}, ""},
		{&pb.SyncSessionRequest{SessionId: sid, Uid: 44, Upserts: map[string][]byte{"k": []byte("null")}, DeletedKeys: []string{"old"}}, "sessionId uid state upserts deletedKeys"},
		{&pb.SyncSessionResponse{DeltaApplied: true}, "deltaApplied"},
	} {
		desc := tc.msg.ProtoReflect().Descriptor()
		t.Run(string(desc.Name()), func(t *testing.T) {
			for i, name := range strings.Fields(tc.names) {
				field := desc.Fields().ByNumber(protoreflect.FieldNumber(i + 1))
				if field == nil || string(field.Name()) != name {
					t.Fatalf("field %d: want %s, got %v", i+1, name, field)
				}
			}
			data, err := proto.Marshal(tc.msg)
			if err != nil {
				t.Fatal(err)
			}
			dst := tc.msg.ProtoReflect().New().Interface()
			if err := proto.Unmarshal(data, dst); err != nil || !proto.Equal(dst, tc.msg) {
				t.Fatalf("binary round trip: %v, %v", dst, err)
			}
			// Getter-based callers depend on nil receivers returning the field's zero value.
			v := reflect.ValueOf(dst)
			for _, field := range reflect.VisibleFields(v.Elem().Type()) {
				if !field.IsExported() || field.Tag.Get("protobuf") == "" {
					continue
				}
				name := "Get" + field.Name
				got := v.MethodByName(name).Call(nil)[0].Interface()
				if !reflect.DeepEqual(got, v.Elem().FieldByIndex(field.Index).Interface()) {
					t.Errorf("%s returned %v", name, got)
				}
				if !reflect.Zero(v.Type()).MethodByName(name).Call(nil)[0].IsZero() {
					t.Errorf("nil receiver %s returned nonzero value", name)
				}
			}
			// Ensure text diagnostics can be read back, including binary and 64-bit IDs.
			text := dst.(interface{ String() string }).String()
			proto.Reset(dst)
			if proto.Size(dst) != 0 {
				t.Fatal("reset left stale fields")
			}
			if err := prototext.Unmarshal([]byte(text), dst); err != nil || !proto.Equal(dst, tc.msg) {
				t.Fatalf("text round trip: %q, %v", text, err)
			}
		})
	}
}

// A method missing on an older peer must fail explicitly, not appear to
// have succeeded with an empty response. Also verify interceptor dispatch.
func TestUnimplementedRPCs(t *testing.T) {
	lis := bufconn.Listen(1 << 20)
	observed := make(chan string, 1)
	server := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		observed <- info.FullMethod
		return next(ctx, req)
	}))
	pb.RegisterSeedServer(server, pb.UnimplementedSeedServer{})
	pb.RegisterMemberServer(server, pb.UnimplementedMemberServer{})
	go func() {
		if err := server.Serve(lis); err != nil {
			t.Errorf("serve: %v", err)
		}
	}()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	for name, client := range map[string]any{"Seed": pb.NewSeedClient(conn), "Member": pb.NewMemberClient(conn)} {
		value := reflect.ValueOf(client)
		for i := 0; i < value.NumMethod(); i++ {
			method := value.Method(i)
			path := "/clusterpb." + name + "/" + value.Type().Method(i).Name
			t.Run(path, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()
				req := reflect.New(method.Type().In(1).Elem())
				result := method.Call([]reflect.Value{reflect.ValueOf(ctx), req})
				err, _ := result[1].Interface().(error)
				if !result[0].IsNil() || status.Code(err) != codes.Unimplemented {
					t.Fatalf("%s: %v", path, err)
				}
				select {
				case got := <-observed:
					if got != path {
						t.Fatalf("wrong method %s", got)
					}
				case <-ctx.Done():
					t.Fatal("request never reached the interceptor")
				}
			})
		}
	}
}
