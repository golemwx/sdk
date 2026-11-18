// Package capability 包装跨插件能力调用的反向 RPC
package capability

import (
	"context"

	"github.com/golemwx/sdk/capability"
	"github.com/golemwx/sdk/internal/fault"
	capabilityrpc "github.com/golemwx/sdk/internal/rpc/capability"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	"google.golang.org/grpc"
)

// Client 只发送能力名及载荷，提供者由 frame 决定
type Client struct {
	remote capabilityrpc.ServiceClient // 反向服务客户端
}

// NewClient 构造当前插件连接上的调用能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: capabilityrpc.NewServiceClient(connection)}
}

// Call 发送载荷并保留标准 gRPC 状态
func (client *Client) Call(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	if err := fault.Context(ctx, "capability.call"); err != nil {
		return nil, err
	}
	response, err := client.remote.Call(ctx, &capabilityrpc.CallRequest{Request: request})
	return response.GetResult(), err
}

// server 绑定当前连接的调用者身份
type server struct {
	capabilityrpc.UnimplementedServiceServer                    // 服务基础实现
	implementation                           capability.Ability // 当前插件专属路由入口
}

// Register 注册当前连接的调用路由
func Register(target *grpc.Server, implementation capability.Ability) {
	capabilityrpc.RegisterServiceServer(target, &server{implementation: implementation})
}

// Call 解包并转发调用
func (server *server) Call(ctx context.Context, request *capabilityrpc.CallRequest) (*capabilityrpc.CallResponse, error) {
	result, err := server.implementation.Call(ctx, request.GetRequest())
	return &capabilityrpc.CallResponse{Result: result}, err
}
