package message

import (
	"context"

	messageability "github.com/golemwx/sdk/business/message"
	messagerpc "github.com/golemwx/sdk/internal/rpc/message"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将请求交给 frame 的业务实现
type server struct {
	messagerpc.UnimplementedServiceServer                        // 服务基础实现
	implementation                        messageability.Ability // frame 业务实现
}

// Register 注册消息服务，未提供实现时保留标准未实现响应
func Register(target *grpc.Server, implementation messageability.Ability) {
	if implementation != nil {
		messagerpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// Send 验证必要输入并调用业务实现
func (server *server) Send(ctx context.Context, request *messagerpc.SendRequest) (*messagerpc.SendResponse, error) {
	if request.GetMessage() == nil {
		return nil, status.Error(codes.InvalidArgument, "消息不能为空")
	}
	receipt, err := server.implementation.Send(ctx, request.Message)
	return &messagerpc.SendResponse{Receipt: receipt}, err
}

// Revoke 验证目标并调用业务实现
func (server *server) Revoke(ctx context.Context, request *messagerpc.RevokeRequest) (*messagerpc.RevokeResponse, error) {
	if request.GetReceiver() == "" || request.GetID() == 0 {
		return nil, status.Error(codes.InvalidArgument, "接收者和消息 ID 不能为空")
	}
	return &messagerpc.RevokeResponse{}, server.implementation.Revoke(ctx, request.Receiver, request.ID)
}
