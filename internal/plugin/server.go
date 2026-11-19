// Package plugin 将插件运行时接入生成的 RPC 服务
package plugin

import (
	"context"

	pluginrpc "github.com/golemwx/sdk/internal/rpc/plugin"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	commandtype "github.com/golemwx/sdk/types/command"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc"
)

// Handler 是适配器实际使用的运行时契约
type Handler interface {
	Describe(context.Context) (*plugintype.Descriptor, error)
	Initialize(context.Context, uint32) error
	CheckConfig(context.Context, []byte) (bool, error)
	ApplyConfig(context.Context, []byte) error
	CancelConfig(context.Context, []byte) error
	Load(context.Context) error
	Enable(context.Context) error
	Disable(context.Context) error
	Unload(context.Context) error
	Observe(context.Context, *eventtype.Event) error
	Consume(context.Context, *eventtype.Event) (bool, error)
	Command(context.Context, *commandtype.Invocation) (string, error)
	Capability(context.Context, *capabilitytype.Request) (*capabilitytype.Result, error)
	LeaseExpired(context.Context, *sessiontype.Lease) error
}

// server 仅负责解包与转交，不拥有插件生命周期策略
type server struct {
	pluginrpc.UnimplementedPluginControlServiceServer          // 控制服务基础实现
	pluginrpc.UnimplementedPluginBusinessServiceServer         // 业务服务基础实现
	handler                                            Handler // 实际运行时
}

// Register 注册插件控制和业务服务
func Register(target *grpc.Server, handler Handler) {
	adapter := &server{handler: handler}
	pluginrpc.RegisterPluginControlServiceServer(target, adapter)
	pluginrpc.RegisterPluginBusinessServiceServer(target, adapter)
}

// Describe 返回公共描述
func (server *server) Describe(ctx context.Context, request *pluginrpc.DescribeRequest) (*pluginrpc.DescribeResponse, error) {
	descriptor, err := server.handler.Describe(ctx)
	return &pluginrpc.DescribeResponse{PluginDescriptor: descriptor}, err
}

// Initialize 初始化反向连接
func (server *server) Initialize(ctx context.Context, request *pluginrpc.InitializeRequest) (*pluginrpc.InitializeResponse, error) {
	return &pluginrpc.InitializeResponse{}, server.handler.Initialize(ctx, request.GetBrokerID())
}

// CheckConfig 校验完整配置段
func (server *server) CheckConfig(ctx context.Context, request *pluginrpc.ConfigRequest) (*pluginrpc.ConfigResponse, error) {
	changed, err := server.handler.CheckConfig(ctx, request.GetData())
	return &pluginrpc.ConfigResponse{Changed: changed}, err
}

// ApplyConfig 应用完整配置段
func (server *server) ApplyConfig(ctx context.Context, request *pluginrpc.ConfigRequest) (*pluginrpc.ApplyConfigResponse, error) {
	return &pluginrpc.ApplyConfigResponse{}, server.handler.ApplyConfig(ctx, request.GetData())
}

// CancelConfig 取消尚未开始应用的候选
func (server *server) CancelConfig(ctx context.Context, request *pluginrpc.CancelConfigRequest) (*pluginrpc.CancelConfigResponse, error) {
	return &pluginrpc.CancelConfigResponse{}, server.handler.CancelConfig(ctx, request.GetData())
}

// Load 加载插件资源
func (server *server) Load(ctx context.Context, request *pluginrpc.LoadRequest) (*pluginrpc.LoadResponse, error) {
	return &pluginrpc.LoadResponse{}, server.handler.Load(ctx)
}

// Enable 启用插件
func (server *server) Enable(ctx context.Context, request *pluginrpc.EnableRequest) (*pluginrpc.EnableResponse, error) {
	return &pluginrpc.EnableResponse{}, server.handler.Enable(ctx)
}

// Disable 停止业务并排空
func (server *server) Disable(ctx context.Context, request *pluginrpc.DisableRequest) (*pluginrpc.DisableResponse, error) {
	return &pluginrpc.DisableResponse{}, server.handler.Disable(ctx)
}

// Unload 卸载加载期资源
func (server *server) Unload(ctx context.Context, request *pluginrpc.UnloadRequest) (*pluginrpc.UnloadResponse, error) {
	return &pluginrpc.UnloadResponse{}, server.handler.Unload(ctx)
}

// Observe 转交观察事件
func (server *server) Observe(ctx context.Context, request *pluginrpc.ObserveRequest) (*pluginrpc.ObserveResponse, error) {
	return &pluginrpc.ObserveResponse{}, server.handler.Observe(ctx, request.GetEvent())
}

// Consume 转交消费者事件
func (server *server) Consume(ctx context.Context, request *pluginrpc.ConsumeRequest) (*pluginrpc.ConsumeResponse, error) {
	handled, err := server.handler.Consume(ctx, request.GetEvent())
	return &pluginrpc.ConsumeResponse{Handled: handled}, err
}

// Command 转交命令并返回帮助文本
func (server *server) Command(ctx context.Context, request *pluginrpc.CommandRequest) (*pluginrpc.CommandResponse, error) {
	text, err := server.handler.Command(ctx, request.GetInvocation())
	return &pluginrpc.CommandResponse{Text: text}, err
}

// Capability 转交全局能力调用
func (server *server) Capability(ctx context.Context, request *pluginrpc.CapabilityRequest) (*pluginrpc.CapabilityResponse, error) {
	result, err := server.handler.Capability(ctx, request.GetRequest())
	return &pluginrpc.CapabilityResponse{Result: result}, err
}

// LeaseExpired 转交专属到期通知
func (server *server) LeaseExpired(ctx context.Context, request *pluginrpc.LeaseExpiredRequest) (*pluginrpc.LeaseExpiredResponse, error) {
	return &pluginrpc.LeaseExpiredResponse{}, server.handler.LeaseExpired(ctx, request.GetLease())
}
