package chatroom

import (
	"context"

	chatroomability "github.com/golemwx/sdk/business/chatroom"
	chatroomrpc "github.com/golemwx/sdk/internal/rpc/chatroom"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将群业务转交 frame
type server struct {
	chatroomrpc.UnimplementedServiceServer                         // 服务基础实现
	implementation                         chatroomability.Ability // frame 业务实现
}

// Register 注册已提供的群业务实现
func Register(target *grpc.Server, implementation chatroomability.Ability) {
	if implementation != nil {
		chatroomrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// Members 校验群标识并查询成员
func (server *server) Members(ctx context.Context, request *chatroomrpc.MembersRequest) (*chatroomrpc.MembersResponse, error) {
	if request.GetChatroom() == "" {
		return nil, status.Error(codes.InvalidArgument, "群标识不能为空")
	}
	members, err := server.implementation.Members(ctx, request.Chatroom)
	return &chatroomrpc.MembersResponse{Members: members}, err
}
