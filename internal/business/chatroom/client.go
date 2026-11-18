// Package chatroom 包装群业务 RPC
package chatroom

import (
	"context"

	"github.com/golemwx/sdk/internal/fault"
	chatroomrpc "github.com/golemwx/sdk/internal/rpc/chatroom"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	"google.golang.org/grpc"
)

// Client 实现公开群业务能力
type Client struct {
	remote chatroomrpc.ServiceClient // 传输客户端
}

// NewClient 构造群业务客户端
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: chatroomrpc.NewServiceClient(connection)}
}

// Members 查询群成员
func (client *Client) Members(ctx context.Context, room string) ([]*chatroomtype.Member, error) {
	if err := fault.Context(ctx, "chatroom.members"); err != nil {
		return nil, err
	}
	response, err := client.remote.Members(ctx, &chatroomrpc.MembersRequest{Chatroom: room})
	if err != nil {
		return nil, err
	}
	return response.GetMembers(), nil
}
