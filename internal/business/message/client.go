// Package message 包装消息业务的 RPC 调用
package message

import (
	"context"

	"github.com/golemwx/sdk/internal/fault"
	messagerpc "github.com/golemwx/sdk/internal/rpc/message"
	messagetype "github.com/golemwx/sdk/types/message"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开消息能力
type Client struct {
	remote messagerpc.ServiceClient // 生成的传输客户端
}

// NewClient 构造连接上的消息能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: messagerpc.NewServiceClient(connection)}
}

// Send 发送公共消息类型并直接返回公共回执
func (client *Client) Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error) {
	if err := fault.Context(ctx, "message.send"); err != nil {
		return nil, err
	}
	response, err := client.remote.Send(ctx, &messagerpc.SendRequest{Message: message})
	if err != nil {
		return nil, err
	}
	return response.GetReceipt(), nil
}

// Revoke 撤回消息，保留并检查响应中的业务状态
func (client *Client) Revoke(ctx context.Context, receiver string, id uint64) error {
	if err := fault.Context(ctx, "message.revoke"); err != nil {
		return err
	}
	response, err := client.remote.Revoke(ctx, &messagerpc.RevokeRequest{Receiver: receiver, ID: id})
	if err != nil {
		return err
	}
	if response.Code != 0 {
		return status.Error(codes.Internal, response.Message)
	}
	return nil
}
