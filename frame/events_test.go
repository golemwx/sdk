package frame

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/golemwx/sdk/internal/framework"
	pluginrpc "github.com/golemwx/sdk/internal/rpc/plugin"
	"github.com/golemwx/sdk/topic"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
	eventtype "github.com/golemwx/sdk/types/event"
	messagetype "github.com/golemwx/sdk/types/message"
	plugintype "github.com/golemwx/sdk/types/plugin"
	systemtype "github.com/golemwx/sdk/types/system"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// eventServer 记录真实 RPC 解码后的两种投递
type eventServer struct {
	pluginrpc.UnimplementedPluginBusinessServiceServer                       // 其余业务服务基础实现
	observed                                           chan *eventtype.Event // 观察事件
	consumed                                           chan *eventtype.Event // 消费事件
}

// Observe 记录解码后的独立观察事件
func (server *eventServer) Observe(ctx context.Context, request *pluginrpc.ObserveRequest) (*pluginrpc.ObserveResponse, error) {
	select {
	case server.observed <- request.Event:
		return &pluginrpc.ObserveResponse{}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Consume 记录解码后的消费事件并返回处理成功
func (server *eventServer) Consume(ctx context.Context, request *pluginrpc.ConsumeRequest) (*pluginrpc.ConsumeResponse, error) {
	select {
	case server.consumed <- request.Event:
		return &pluginrpc.ConsumeResponse{Handled: true}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// TestEventServerCancellation 验证回报队列已满时，取消能释放两种 RPC 回调
func TestEventServerCancellation(test *testing.T) {
	server := &eventServer{observed: make(chan *eventtype.Event, 1), consumed: make(chan *eventtype.Event, 1)}
	server.observed <- &eventtype.Event{}
	server.consumed <- &eventtype.Event{}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	cases := []struct {
		name  string                // 投递模式
		call  func() error          // 待验证的取消调用
		queue chan *eventtype.Event // 已满的回报队列
	}{
		{"观察", func() error { _, err := server.Observe(ctx, &pluginrpc.ObserveRequest{}); return err }, server.observed},
		{"消费", func() error { _, err := server.Consume(ctx, &pluginrpc.ConsumeRequest{}); return err }, server.consumed},
	}
	for _, item := range cases {
		test.Run(item.name, func(test *testing.T) {
			budget, release := context.WithTimeout(test.Context(), time.Second)
			defer release()
			done := make(chan error, 1)
			go func() { done <- item.call() }()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					test.Fatalf("回报队列已满时应响应取消：%v", err)
				}
			case <-budget.Done():
				// 取消逻辑回归时释放满队列，避免测试失败后留下阻塞的发送者
				select {
				case <-item.queue:
				default:
				}
				test.Fatalf("RPC 回调未在预算内响应取消：%v", budget.Err())
			}
		})
	}
}

// receiveEvent 在本次调用预算内等待事件，缺失投递时报告用例失败
func receiveEvent(ctx context.Context, test *testing.T, events <-chan *eventtype.Event) *eventtype.Event {
	test.Helper()
	select {
	case event := <-events:
		return event
	case <-ctx.Done():
		test.Fatalf("等待事件投递失败：%v", ctx.Err())
		return nil
	}
}

// TestClientEventsRPC 验证全部 oneof 的跨进程契约、重叠订阅去重与会话租约筛选
func TestClientEventsRPC(test *testing.T) {
	listener := bufconn.Listen(1 << 20)
	server := &eventServer{observed: make(chan *eventtype.Event, 1), consumed: make(chan *eventtype.Event, 1)}
	rpcServer := grpc.NewServer()
	pluginrpc.RegisterPluginBusinessServiceServer(rpcServer, server)
	serveDone := make(chan error, 1)
	go func() { serveDone <- rpcServer.Serve(listener) }()
	test.Cleanup(func() {
		rpcServer.Stop()
		_ = listener.Close()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(test.Context()), 10*time.Second)
		defer cancel()
		select {
		case err := <-serveDone:
			if err != nil {
				test.Errorf("事件测试服务退出失败：%v", err)
			}
		case <-ctx.Done():
			test.Errorf("等待事件测试服务退出失败：%v", ctx.Err())
		}
	})
	connection, err := grpc.NewClient("passthrough:///events",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { _ = connection.Close() })
	services, err := NewServices()
	if err != nil {
		test.Fatal(err)
	}
	descriptor := &plugintype.Descriptor{Metadata: &plugintype.Metadata{ID: "event-client"}}
	for _, name := range []string{topic.MessageAll, topic.MessageText, topic.MessageSystem, topic.SystemAll, topic.ContactAll, topic.ChatroomAll, topic.ChatroomMemberAll} {
		for _, mode := range []plugintype.SubscribeMode{plugintype.SubscribeModeObserver, plugintype.SubscribeModeConsumer} {
			descriptor.Subscriptions = append(descriptor.Subscriptions, &plugintype.Subscription{Topic: name, Mode: mode})
		}
	}
	client := &Client{services: services, descriptor: descriptor, ctx: test.Context(), business: pluginrpc.NewPluginBusinessServiceClient(connection)}

	before := &contacttype.Contact{Username: "alice", Nickname: "旧昵称"}
	after := &contacttype.Contact{Username: "alice", Nickname: "新昵称"}
	room := &contacttype.Contact{Username: "room", Type: contacttype.TypeChatroom}
	member := &chatroomtype.Member{Chatroom: "room", Username: "alice", Ticket: "friend-ticket"}
	mask := &fieldmaskpb.FieldMask{Paths: []string{"nickname", "avatar.small"}}
	timestamp := timestamppb.New(time.Unix(1700000000, 123456789))
	announcement := &chatroomtype.Announcement{Content: "新公告", Editor: "alice", Timestamp: timestamp}
	revoke := &messagetype.Message{ID: 18446744073709551615, Sender: before, Data: &messagetype.Message_System{System: &messagetype.System{Data: &messagetype.System_Revoke{Revoke: &messagetype.Revoke{Conversation: "room", MessageID: 18446744073709551614}}}}}
	pat := &messagetype.Message{Sender: before, Data: &messagetype.Message_Pat{Pat: &messagetype.Pat{Conversation: "room", From: "alice", To: "bob"}}}
	quoted := &messagetype.Message{
		ID:      18446744073709551615,
		Type:    &messagetype.Type{Code: 3, Desc: "图片", Topic: topic.MessageImage, Direction: messagetype.DirectionMutual},
		Sender:  &contacttype.Contact{Username: "other-room", Nickname: "其他群"},
		Member:  &chatroomtype.Member{Chatroom: "other-room", Username: "other-member", DisplayName: "其他成员"},
		Content: "被引用的原消息", Raw: "<msg>原消息</msg>", Timestamp: timestamp,
		Data: &messagetype.Message_Image{Image: &messagetype.Image{Media: &messagetype.Media{FileID: "original-image"}}},
	}
	cases := []struct {
		event        *eventtype.Event // 待投递的业务事实
		conversation string           // 实际聊天会话，空字符串表示不受租约筛选
	}{
		{&eventtype.Event{Topic: topic.MessageText, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: before, Direction: messagetype.DirectionInbound, Content: "hello", Timestamp: timestamp}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessageText, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: room, Receiver: before, Direction: messagetype.DirectionOutbound}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessageQuote, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: before, Quote: quoted,
			Data: &messagetype.Message_Text{Text: &messagetype.Text{Content: "引用回复"}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessageEmoji, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: before, Quote: quoted,
			Data: &messagetype.Message_Emoji{Emoji: &messagetype.Emoji{Media: &messagetype.Media{MD5: "emoji-md5"}}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessageImage, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: before, Quote: quoted,
			Data: &messagetype.Message_Image{Image: &messagetype.Image{Media: &messagetype.Media{FileID: "image-id"}}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessageVideo, Data: &eventtype.Event_Message{Message: &messagetype.Message{Receiver: before, Direction: messagetype.DirectionOutbound, Quote: quoted,
			Data: &messagetype.Message_Video{Video: &messagetype.Video{Media: &messagetype.Media{FileID: "video-id"}, Duration: 1.5}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessageQuote, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: &contacttype.Contact{Username: "bob"}, Quote: quoted,
			Data: &messagetype.Message_Text{Text: &messagetype.Text{Content: "引用回复"}}}}}, "bob"},
		{&eventtype.Event{Topic: topic.MessageSystem, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: room, Data: &messagetype.Message_System{System: &messagetype.System{}}}}}, "room"},
		{&eventtype.Event{Topic: topic.MessageRevoked, Data: &eventtype.Event_Message{Message: revoke}}, "room"},
		{&eventtype.Event{Topic: topic.MessagePat, Data: &eventtype.Event_Message{Message: pat}}, "room"},
		{&eventtype.Event{Topic: topic.MessageRevoked, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: before, Data: &messagetype.Message_System{System: &messagetype.System{Data: &messagetype.System_Revoke{Revoke: &messagetype.Revoke{MessageID: 42}}}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessagePat, Data: &eventtype.Event_Message{Message: &messagetype.Message{Receiver: before, Direction: messagetype.DirectionOutbound, Data: &messagetype.Message_Pat{Pat: &messagetype.Pat{From: "alice", To: "bob"}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.MessagePat, Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: before, Direction: messagetype.DirectionInbound, Data: &messagetype.Message_Pat{Pat: &messagetype.Pat{From: "alice", To: "bob"}}}}}, "alice"},
		{&eventtype.Event{Topic: topic.SystemStart, Data: &eventtype.Event_SystemStart{SystemStart: &systemtype.Start{}}}, ""},
		{&eventtype.Event{Topic: topic.SystemLogin, Data: &eventtype.Event_SystemLogin{SystemLogin: &systemtype.Login{QRCode: []byte{0xff, 0xd8, 0x00, 0x80, 0xfe, 0xff, 0xd9}}}}, ""},
		{&eventtype.Event{Topic: topic.SystemLogin, Data: &eventtype.Event_SystemLogin{SystemLogin: &systemtype.Login{QRCodeURL: "https://example.com/login/qr"}}}, ""},
		{&eventtype.Event{Topic: topic.SystemLogin, Data: &eventtype.Event_SystemLogin{SystemLogin: &systemtype.Login{QRCode: []byte{0xff, 0xd8, 0x00, 0x80, 0xfe, 0xff, 0xd9}, QRCodeURL: "https://example.com/login/qr"}}}, ""},
		{&eventtype.Event{Topic: topic.SystemLoggedIn, Data: &eventtype.Event_SystemLoggedIn{SystemLoggedIn: &systemtype.LoggedIn{Account: before}}}, ""},
		{&eventtype.Event{Topic: topic.SystemReady, Data: &eventtype.Event_SystemReady{SystemReady: &systemtype.Ready{}}}, ""},
		{&eventtype.Event{Topic: topic.SystemLogout, Data: &eventtype.Event_SystemLogout{SystemLogout: &systemtype.Logout{Reason: systemtype.LogoutReasonSessionInvalid}}}, ""},
		{&eventtype.Event{Topic: topic.SystemStop, Data: &eventtype.Event_SystemStop{SystemStop: &systemtype.Stop{}}}, ""},
		{&eventtype.Event{Topic: topic.ContactAdded, Data: &eventtype.Event_ContactAdded{ContactAdded: &contacttype.Added{Contact: after}}}, ""},
		{&eventtype.Event{Topic: topic.ContactUpdated, Data: &eventtype.Event_ContactUpdated{ContactUpdated: &contacttype.Updated{Before: before, After: after, ChangedFields: mask}}}, ""},
		{&eventtype.Event{Topic: topic.ContactRemoved, Data: &eventtype.Event_ContactRemoved{ContactRemoved: &contacttype.Removed{Contact: before}}}, ""},
		{&eventtype.Event{Topic: topic.ChatroomJoined, Data: &eventtype.Event_ChatroomJoined{ChatroomJoined: &chatroomtype.Joined{Chatroom: room}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomLeft, Data: &eventtype.Event_ChatroomLeft{ChatroomLeft: &chatroomtype.Left{Chatroom: room, Reason: chatroomtype.LeaveReasonQuit}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomUpdated, Data: &eventtype.Event_ChatroomUpdated{ChatroomUpdated: &chatroomtype.Updated{Before: room, After: room, ChangedFields: mask}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomUpdated, Data: &eventtype.Event_ChatroomUpdated{ChatroomUpdated: &chatroomtype.Updated{Before: room}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomMemberJoined, Data: &eventtype.Event_ChatroomMemberJoined{ChatroomMemberJoined: &chatroomtype.MemberJoined{Chatroom: "room", Member: member, Operator: proto.String("inviter"), SourceMessageID: proto.Uint64(18446744073709551615)}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomMemberLeft, Data: &eventtype.Event_ChatroomMemberLeft{ChatroomMemberLeft: &chatroomtype.MemberLeft{Chatroom: "room", Member: member, Reason: chatroomtype.LeaveReasonRemoved, Operator: proto.String("owner"), SourceMessageID: proto.Uint64(18446744073709551614)}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomMemberUpdated, Data: &eventtype.Event_ChatroomMemberUpdated{ChatroomMemberUpdated: &chatroomtype.MemberUpdated{Chatroom: "room", Before: member, After: member, ChangedFields: mask}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomAnnouncementUpdated, Data: &eventtype.Event_ChatroomAnnouncementUpdated{ChatroomAnnouncementUpdated: &chatroomtype.AnnouncementUpdated{Chatroom: "room", After: announcement}}}, "room"},
		{&eventtype.Event{Topic: topic.ChatroomAnnouncementUpdated, Data: &eventtype.Event_ChatroomAnnouncementUpdated{ChatroomAnnouncementUpdated: &chatroomtype.AnnouncementUpdated{Chatroom: "room", Before: announcement, After: &chatroomtype.Announcement{}}}}, "room"},
		{&eventtype.Event{Topic: topic.MessageText}, ""},
	}
	for _, item := range cases {
		event := item.event
		event.ID, event.Timestamp = event.Topic+"/event", timestamp
		test.Run(event.Topic, func(test *testing.T) {
			ctx, cancel := context.WithTimeout(test.Context(), 10*time.Second)
			defer cancel()
			if target := eventConversation(event); target != item.conversation {
				test.Fatalf("会话 %q，期望 %q", target, item.conversation)
			}
			if err := client.Observe(ctx, event); err != nil {
				test.Fatal(err)
			}
			if actual := receiveEvent(ctx, test, server.observed); !proto.Equal(actual, event) {
				test.Fatalf("观察 RPC 丢失事件数据：%v", actual)
			}
			if handled, err := client.Consume(ctx, event); err != nil || !handled {
				test.Fatalf("业务事件未能消费：%v %v", handled, err)
			}
			if actual := receiveEvent(ctx, test, server.consumed); !proto.Equal(actual, event) {
				test.Fatalf("消费 RPC 丢失事件数据：%v", actual)
			}
		})
	}

	// 同时租用联系人与群会话，登录账号和联系人资料不能误用同名租约
	holderDescriptor := proto.Clone(descriptor).(*plugintype.Descriptor)
	holderDescriptor.Metadata.ID = "holder"
	if err := services.hub.Register(&framework.Peer{Descriptor: holderDescriptor, Context: test.Context()}); err != nil {
		test.Fatal(err)
	}
	services.hub.SetActive("holder", true)
	test.Cleanup(func() { services.hub.Remove("holder") })
	for _, target := range []string{"room", "alice", "bob"} {
		if _, err := services.hub.Acquire(test.Context(), "holder", target, time.Hour); err != nil {
			test.Fatal(err)
		}
	}
	holderClient := &Client{services: services, descriptor: holderDescriptor, ctx: test.Context(), business: client.business}
	for _, item := range cases {
		test.Run("租约/"+item.event.Topic, func(test *testing.T) {
			ctx, cancel := context.WithTimeout(test.Context(), 10*time.Second)
			defer cancel()
			if handled, err := client.Consume(ctx, item.event); err != nil || handled != (item.conversation == "") {
				test.Fatalf("租约消费筛选错误：%v %v，会话 %q", handled, err, item.conversation)
			}
			if item.conversation == "" {
				receiveEvent(ctx, test, server.consumed)
			}
			if err := client.Observe(ctx, item.event); err != nil {
				test.Fatal(err)
			}
			receiveEvent(ctx, test, server.observed)
			if handled, err := holderClient.Consume(ctx, item.event); err != nil || !handled {
				test.Fatalf("持有插件仍应消费已订阅事件：%v %v", handled, err)
			}
			receiveEvent(ctx, test, server.consumed)
		})
	}
	for _, event := range []*eventtype.Event{nil, {Topic: "contact_extra::updated"}} {
		if err := client.Observe(test.Context(), event); err != nil {
			test.Fatal(err)
		}
		if handled, err := client.Consume(test.Context(), event); err != nil || handled {
			test.Fatalf("未订阅或空事件不能投递：%v %v", handled, err)
		}
	}
	if len(server.observed) != 0 || len(server.consumed) != 0 {
		test.Fatal("未订阅事件、空事件或重叠订阅导致了额外 RPC")
	}
}
