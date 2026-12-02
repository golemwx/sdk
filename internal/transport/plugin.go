// Package transport 维护 go-plugin 配对与 gRPC 连接约定
package transport

import (
	"context"

	"github.com/golemwx/sdk/internal/fault"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
)

const (
	PluginKey       = "golem"  // 插件配对集合的唯一键
	MaxMessageBytes = 20 << 20 // 单次通信消息上限
)

// Endpoint 保存 frame 获得的底层连接，仅在内部使用
type Endpoint struct {
	Connection *grpc.ClientConn     // 插件服务连接
	Broker     *goplugin.GRPCBroker // 反向连接 broker
	Context    context.Context      // go-plugin 在子进程实际退出时取消的生命周期
}

// Adapter 实现 go-plugin 所需的 gRPC 插件接口
type Adapter struct {
	goplugin.NetRPCUnsupportedPlugin                                                // 禁用 net/rpc
	Register                         func(*goplugin.GRPCBroker, *grpc.Server) error // 插件端服务注册
}

// Handshake 返回独立的协议配对配置
func Handshake() goplugin.HandshakeConfig {
	return goplugin.HandshakeConfig{ProtocolVersion: 1, MagicCookieKey: "GOLEM_PLUGIN_MAGIC_COOKIE", MagicCookieValue: "golem-sdk-grpc-v1"}
}

// PluginSet 构造两端一致的插件集合
func PluginSet(register func(*goplugin.GRPCBroker, *grpc.Server) error) goplugin.PluginSet {
	return goplugin.PluginSet{PluginKey: &Adapter{Register: register}}
}

// GRPCServer 在插件进程注册服务
func (adapter *Adapter) GRPCServer(broker *goplugin.GRPCBroker, server *grpc.Server) error {
	if adapter.Register == nil {
		return nil
	}
	return adapter.Register(broker, server)
}

// GRPCClient 在 frame 中返回连接端点
func (adapter *Adapter) GRPCClient(ctx context.Context, broker *goplugin.GRPCBroker, connection *grpc.ClientConn) (any, error) {
	return &Endpoint{Connection: connection, Broker: broker, Context: ctx}, nil
}

// Server 保留 go-plugin 传入的 TLS 选项并统一错误转换
func Server(options []grpc.ServerOption) *grpc.Server {
	options = append(options, grpc.MaxRecvMsgSize(MaxMessageBytes), grpc.MaxSendMsgSize(MaxMessageBytes),
		grpc.UnaryInterceptor(func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (response any, err error) {
			err = fault.Protect("rpc.handler", func() error {
				response, err = handler(ctx, request)
				return err
			})
			return response, fault.Status(err)
		}),
		grpc.StreamInterceptor(func(implementation any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
			err := fault.Protect("rpc.handler", func() error {
				return handler(implementation, stream)
			})
			return fault.Status(err)
		}))
	return grpc.NewServer(options...)
}

// DialOptions 对两端连接施加一致的消息大小限制
func DialOptions() []grpc.DialOption {
	return []grpc.DialOption{grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(MaxMessageBytes), grpc.MaxCallSendMsgSize(MaxMessageBytes))}
}
