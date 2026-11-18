// Package session 包装插件专属的租约 RPC
package session

import (
	"context"
	"time"

	"github.com/golemwx/sdk/internal/fault"
	sessionrpc "github.com/golemwx/sdk/internal/rpc/session"
	"github.com/golemwx/sdk/session"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

// Client 通过当前插件的专属反向连接申请租约
type Client struct {
	remote sessionrpc.ServiceClient // 传输客户端
}

// NewClient 创建租约能力，插件不携带可伪造的持有者 ID
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: sessionrpc.NewServiceClient(connection)}
}

// Acquire 申请联系人或整个群的租约
func (client *Client) Acquire(ctx context.Context, target string, ttl time.Duration) (*sessiontype.Lease, error) {
	if err := fault.Context(ctx, "session.acquire"); err != nil {
		return nil, err
	}
	response, err := client.remote.Acquire(ctx, &sessionrpc.AcquireRequest{Target: target, TTL: durationpb.New(ttl)})
	if err != nil {
		return nil, err
	}
	return response.GetLease(), nil
}

// Renew 显式延长自己的租约
func (client *Client) Renew(ctx context.Context, id string, ttl time.Duration) (*sessiontype.Lease, error) {
	if err := fault.Context(ctx, "session.renew"); err != nil {
		return nil, err
	}
	response, err := client.remote.Renew(ctx, &sessionrpc.RenewRequest{ID: id, TTL: durationpb.New(ttl)})
	if err != nil {
		return nil, err
	}
	return response.GetLease(), nil
}

// Release 主动释放当前插件的租约
func (client *Client) Release(ctx context.Context, id string) error {
	if err := fault.Context(ctx, "session.release"); err != nil {
		return err
	}
	_, err := client.remote.Release(ctx, &sessionrpc.ReleaseRequest{ID: id})
	return err
}

// server 将无持有者字段的请求交给连接绑定的实现
type server struct {
	sessionrpc.UnimplementedServiceServer                 // 服务基础实现
	implementation                        session.Ability // 当前插件专属租约入口
}

// Register 注册连接绑定的租约实现
func Register(target *grpc.Server, implementation session.Ability) {
	sessionrpc.RegisterServiceServer(target, &server{implementation: implementation})
}

// leaseDuration 拒绝无效、非正数或超出 Go duration 范围的输入
func leaseDuration(value *durationpb.Duration) (time.Duration, error) {
	if value == nil || value.CheckValid() != nil || value.AsDuration() <= 0 ||
		!proto.Equal(durationpb.New(value.AsDuration()), value) {
		return 0, status.Error(codes.InvalidArgument, "租约时长无效")
	}
	return value.AsDuration(), nil
}

// Acquire 解包并申请租约
func (server *server) Acquire(ctx context.Context, request *sessionrpc.AcquireRequest) (*sessionrpc.AcquireResponse, error) {
	ttl, err := leaseDuration(request.GetTTL())
	if err != nil {
		return nil, err
	}
	lease, err := server.implementation.Acquire(ctx, request.GetTarget(), ttl)
	return &sessionrpc.AcquireResponse{Lease: lease}, err
}

// Renew 解包并续租
func (server *server) Renew(ctx context.Context, request *sessionrpc.RenewRequest) (*sessionrpc.RenewResponse, error) {
	ttl, err := leaseDuration(request.GetTTL())
	if err != nil {
		return nil, err
	}
	lease, err := server.implementation.Renew(ctx, request.GetID(), ttl)
	return &sessionrpc.RenewResponse{Lease: lease}, err
}

// Release 解包并释放
func (server *server) Release(ctx context.Context, request *sessionrpc.ReleaseRequest) (*sessionrpc.ReleaseResponse, error) {
	return &sessionrpc.ReleaseResponse{}, server.implementation.Release(ctx, request.GetID())
}
