package message

import (
	"context"
	"net"
	"testing"
	"time"

	messagerpc "github.com/golemwx/sdk/internal/rpc/message"
	"github.com/golemwx/sdk/internal/transport"
	contacttype "github.com/golemwx/sdk/types/contact"
	messagetype "github.com/golemwx/sdk/types/message"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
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
	for _, id := range []int64{1, 2} {
		request := <-server.requests
		if request.Receiver != "receiver" || request.ID != id {
			test.Fatalf("撤回请求字段丢失：%v", request)
		}
	}
}

// messageImplementation 提供公开接口的边界测试实现
type messageImplementation struct{}

// Send 原样返回由公共类型定义的发送回执
func (implementation *messageImplementation) Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error) {
	return &messagetype.Receipt{ID: 42, Receiver: message.GetReceiver().GetUsername()}, nil
}

// Revoke 返回可跨进程保留分类的业务错误
func (implementation *messageImplementation) Revoke(ctx context.Context, receiver string, id int64) error {
	return status.Error(codes.NotFound, "消息不存在")
}

// TestMessageServiceBoundary 验证输入检查、公共回执及 frame 业务错误的传递
func TestMessageServiceBoundary(test *testing.T) {
	client := connectMessageService(test, func(target *grpc.Server) { Register(target, &messageImplementation{}) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := client.Send(ctx, nil); err == nil {
		test.Fatal("空消息必须被拒绝")
	}
	if err := client.Revoke(ctx, "", 42); err == nil {
		test.Fatal("空接收者必须被拒绝")
	}
	receipt, err := client.Send(ctx, &messagetype.Message{Receiver: &contacttype.Contact{Username: "receiver"}, Content: "测试"})
	if err != nil || receipt.GetID() != 42 || receipt.GetReceiver() != "receiver" {
		test.Fatalf("公开发送回执丢失：%v %v", receipt, err)
	}
	err = client.Revoke(ctx, "receiver", 42)
	if status.Code(err) != codes.NotFound {
		test.Fatalf("frame 业务错误分类丢失：%v", err)
	}
}
