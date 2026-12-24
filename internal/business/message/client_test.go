package message

import (
	"context"
	"net"
	"testing"
	"time"

	messageability "github.com/golemwx/sdk/business/message"
	messagerpc "github.com/golemwx/sdk/internal/rpc/message"
	"github.com/golemwx/sdk/internal/transport"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
	messagetype "github.com/golemwx/sdk/types/message"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// connectMessageService 建立经过真实编解码和错误拦截器的内存连接
func connectMessageService(test *testing.T, register func(*grpc.Server)) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	register(server)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///message-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		server.Stop()
		_ = listener.Close()
		<-done
		test.Fatal(err)
	}
	test.Cleanup(func() {
		_ = connection.Close()
		server.Stop()
		_ = listener.Close()
		<-done
	})
	return NewClient(connection)
}

// revokeResponseServer 模拟带业务状态码的撤回响应
type revokeResponseServer struct {
	messagerpc.UnimplementedServiceServer                                // 服务基础实现
	requests                              chan *messagerpc.RevokeRequest // 实际收到的请求
}

// Revoke 根据消息 ID 返回成功或非零业务状态
func (server *revokeResponseServer) Revoke(ctx context.Context, request *messagerpc.RevokeRequest) (*messagerpc.RevokeResponse, error) {
	server.requests <- request
	if request.ID == 2 {
		return &messagerpc.RevokeResponse{Code: 123, Message: "超过可撤回时间"}, nil
	}
	return &messagerpc.RevokeResponse{}, nil
}

// TestRevokeResponse 验证撤回保留独立响应，非零状态不能误报成功
func TestRevokeResponse(test *testing.T) {
	server := &revokeResponseServer{requests: make(chan *messagerpc.RevokeRequest, 2)}
	client := connectMessageService(test, func(target *grpc.Server) {
		messagerpc.RegisterServiceServer(target, server)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Revoke(ctx, "receiver", 1); err != nil {
		test.Fatal(err)
	}
	err := client.Revoke(ctx, "receiver", 2)
	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "超过可撤回时间" {
		test.Fatalf("撤回业务状态丢失：%v", err)
	}
	for _, id := range []uint64{1, 2} {
		request := <-server.requests
		if request.Receiver != "receiver" || request.ID != id {
			test.Fatalf("撤回请求字段丢失：%v", request)
		}
	}
}

// messageImplementation 提供公开接口的边界测试实现
type messageImplementation struct {
	sent            *messagetype.Message // 实际收到的发送消息
	sendError       error                // 下游发送结果
	revokedReceiver string               // 实际收到的撤回会话
	revokedID       uint64               // 实际收到的撤回目标
}

// Send 原样返回由公共类型定义的发送回执
func (implementation *messageImplementation) Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error) {
	implementation.sent = message
	if implementation.sendError != nil {
		return nil, implementation.sendError
	}
	if message.GetPat().GetTo() == "missing" {
		return nil, status.Error(codes.NotFound, "用户不存在")
	}
	return &messagetype.Receipt{ID: 18446744073709551615, Receiver: message.GetReceiver().GetUsername()}, nil
}

// Revoke 返回可跨进程保留分类的业务错误
func (implementation *messageImplementation) Revoke(ctx context.Context, receiver string, id uint64) error {
	implementation.revokedReceiver = receiver
	implementation.revokedID = id
	return status.Error(codes.NotFound, "消息不存在")
}

// TestMessageServiceBoundary 验证结构检查、业务参数透传和下游错误分类
func TestMessageServiceBoundary(test *testing.T) {
	implementation := &messageImplementation{}
	client := connectMessageService(test, func(target *grpc.Server) { Register(target, implementation) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.Send(ctx, nil); status.Code(err) != codes.InvalidArgument || implementation.sent != nil {
		test.Fatalf("空消息结构必须在边界拒绝：%v", err)
	}
	if err := client.Revoke(ctx, "", 0); status.Code(err) != codes.NotFound ||
		implementation.revokedReceiver != "" || implementation.revokedID != 0 {
		test.Fatalf("撤回业务参数应交给下游，保留原值和错误：%v", err)
	}
	receipt, err := client.Send(ctx, &messagetype.Message{Receiver: &contacttype.Contact{Username: "receiver"}, Content: "测试"})
	if err != nil || receipt.GetID() != 18446744073709551615 || receipt.GetReceiver() != "receiver" {
		test.Fatalf("公开发送回执丢失：%v %v", receipt, err)
	}
	err = client.Revoke(ctx, "receiver", 42)
	if status.Code(err) != codes.NotFound {
		test.Fatalf("frame 业务错误分类丢失：%v", err)
	}
}

// TestQuotedMessagesRPC 验证引用与各类正文共存，完整保留原消息和无符号消息 ID
func TestQuotedMessagesRPC(test *testing.T) {
	implementation := &messageImplementation{}
	client := connectMessageService(test, func(target *grpc.Server) { Register(target, implementation) })
	quoted := &messagetype.Message{
		ID: 18446744073709551615, Type: &messageability.TypeImage,
		Direction: messagetype.DirectionInbound,
		Sender:    &contacttype.Contact{Username: "room@chatroom", Nickname: "张三"},
		Member:    &chatroomtype.Member{Chatroom: "room@chatroom", Username: "wxid_member", DisplayName: "群昵称"},
		Content:   "被引用的图片", Raw: "<msg><img/></msg>",
		Timestamp: timestamppb.New(time.Unix(1700000000, 0)),
		Data:      &messagetype.Message_Image{Image: &messagetype.Image{Media: &messagetype.Media{FileID: "original-image"}}},
	}
	cases := []struct {
		name    string               // 当前消息正文种类
		message *messagetype.Message // 待发送的引用回复
	}{
		{"文本仅引用 ID", &messagetype.Message{Type: &messageability.TypeQuote, Quote: &messagetype.Message{ID: 18446744073709551615},
			Data: &messagetype.Message_Text{Text: &messagetype.Text{Content: "收到"}}}},
		{"文本完整引用元数据", &messagetype.Message{Type: &messageability.TypeQuote, Quote: quoted,
			Data: &messagetype.Message_Text{Text: &messagetype.Text{Content: "收到"}}}},
		{"表情引用图片", &messagetype.Message{Type: &messageability.TypeEmoji, Quote: quoted,
			Data: &messagetype.Message_Emoji{Emoji: &messagetype.Emoji{Media: &messagetype.Media{MD5: "emoji-md5"}}}}},
		{"图片引用图片", &messagetype.Message{Type: &messageability.TypeImage, Quote: quoted,
			Data: &messagetype.Message_Image{Image: &messagetype.Image{Media: &messagetype.Media{FileID: "reply-image"}}}}},
		{"视频引用图片", &messagetype.Message{Type: &messageability.TypeVideo, Quote: quoted,
			Data: &messagetype.Message_Video{Video: &messagetype.Video{Media: &messagetype.Media{FileID: "reply-video"}, Duration: 1.5}}}},
		{"空引用目标透传", &messagetype.Message{Quote: &messagetype.Message{}}},
	}
	for _, item := range cases {
		test.Run(item.name, func(test *testing.T) {
			ctx, cancel := context.WithTimeout(test.Context(), 5*time.Second)
			defer cancel()
			item.message.Receiver = &contacttype.Contact{Username: "receiver"}
			receipt, err := client.Send(ctx, item.message)
			if err != nil || receipt.GetID() != 18446744073709551615 {
				test.Fatalf("发送回执丢失无符号 ID：%v %v", receipt, err)
			}
			if !proto.Equal(implementation.sent, item.message) {
				test.Fatalf("正文或引用数据丢失：收到 %v，期望 %v", implementation.sent, item.message)
			}
			if quote := implementation.sent.GetQuote(); quote != nil {
				expected := item.message.GetQuote()
				if quote.GetID() != expected.GetID() || quote.GetType().GetCode() != expected.GetType().GetCode() ||
					quote.GetSender().GetUsername() != expected.GetSender().GetUsername() ||
					quote.GetSender().GetNickname() != expected.GetSender().GetNickname() ||
					quote.GetMember().GetUsername() != expected.GetMember().GetUsername() ||
					quote.GetContent() != expected.GetContent() ||
					!quote.GetTimestamp().AsTime().Equal(expected.GetTimestamp().AsTime()) {
					test.Fatalf("引用元数据字段丢失：%v", quote)
				}
			}
		})
	}
	ctx, cancel := context.WithTimeout(test.Context(), 5*time.Second)
	defer cancel()
	implementation.sendError = status.Error(codes.InvalidArgument, "引用目标不存在")
	message := &messagetype.Message{Quote: &messagetype.Message{}}
	if _, err := client.Send(ctx, message); status.Code(err) != codes.InvalidArgument ||
		status.Convert(err).Message() != "引用目标不存在" || !proto.Equal(implementation.sent, message) {
		test.Fatalf("引用校验应由下游完成并返回原始分类：%v", err)
	}
	if err := client.Revoke(ctx, "receiver", 18446744073709551615); status.Code(err) != codes.NotFound || implementation.revokedID != 18446744073709551615 {
		test.Fatalf("撤回消息 ID 或错误分类丢失：%d %v", implementation.revokedID, err)
	}
}

// TestPatMessageRPC 验证拍一拍通过统一发送入口传递载荷、回执及业务错误
func TestPatMessageRPC(test *testing.T) {
	implementation := &messageImplementation{}
	client := connectMessageService(test, func(target *grpc.Server) { Register(target, implementation) })
	cases := []struct {
		name     string     // 业务场景
		receiver string     // 目标会话
		username string     // 被拍用户
		code     codes.Code // 预期错误分类
		emptyPat bool       // 是否省略拍一拍结构
		err      error      // 下游发送错误
	}{
		{name: "单聊", receiver: "alice", username: "alice", code: codes.OK},
		{name: "群聊", receiver: "room@chatroom", username: "alice", code: codes.OK},
		{name: "会话缺失透传", username: "alice", code: codes.OK},
		{name: "被拍用户缺失透传", receiver: "room@chatroom", code: codes.OK},
		{name: "拍一拍载荷缺失透传", receiver: "room@chatroom", code: codes.OK, emptyPat: true},
		{name: "业务错误", receiver: "room@chatroom", username: "missing", code: codes.NotFound},
		{name: "下游拒绝无效参数", code: codes.InvalidArgument, emptyPat: true,
			err: status.Error(codes.InvalidArgument, "拍一拍参数无效")},
	}
	for _, item := range cases {
		test.Run(item.name, func(test *testing.T) {
			ctx, cancel := context.WithTimeout(test.Context(), 5*time.Second)
			defer cancel()
			implementation.sent = nil
			implementation.sendError = item.err
			message := &messagetype.Message{
				Receiver: &contacttype.Contact{Username: item.receiver},
				Data:     &messagetype.Message_Pat{Pat: &messagetype.Pat{To: item.username}},
			}
			if item.emptyPat {
				message.Data = &messagetype.Message_Pat{}
			}
			receipt, err := client.Send(ctx, message)
			if status.Code(err) != item.code {
				test.Fatalf("拍一拍错误分类丢失：%v", err)
			}
			if item.err != nil && status.Convert(err).Message() != status.Convert(item.err).Message() {
				test.Fatalf("下游业务错误说明丢失：%v", err)
			}
			if !proto.Equal(implementation.sent, message) {
				test.Fatalf("拍一拍消息载荷丢失：%v", implementation.sent)
			}
			if err == nil && (receipt.GetID() != 18446744073709551615 || receipt.GetReceiver() != item.receiver) {
				test.Fatalf("拍一拍公共回执不完整：%v", receipt)
			}
		})
	}
	ctx, cancel := context.WithCancel(test.Context())
	cancel()
	message := &messagetype.Message{Receiver: &contacttype.Contact{Username: "alice"},
		Data: &messagetype.Message_Pat{Pat: &messagetype.Pat{To: "alice"}}}
	if _, err := client.Send(ctx, message); status.Code(err) != codes.Canceled {
		test.Fatalf("拍一拍必须响应取消：%v", err)
	}
	if _, err := client.Send(nil, message); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("拍一拍必须拒绝空 context：%v", err)
	}
}
