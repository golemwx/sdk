package frame

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	capabilityserver "github.com/golemwx/sdk/internal/capability"
	"github.com/golemwx/sdk/internal/fault"
	frameserver "github.com/golemwx/sdk/internal/frame"
	"github.com/golemwx/sdk/internal/framework"
	"github.com/golemwx/sdk/internal/logging"
	pluginrpc "github.com/golemwx/sdk/internal/rpc/plugin"
	sessionserver "github.com/golemwx/sdk/internal/session"
	"github.com/golemwx/sdk/internal/transport"
	"github.com/golemwx/sdk/topic"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	commandtype "github.com/golemwx/sdk/types/command"
	eventtype "github.com/golemwx/sdk/types/event"
	messagetype "github.com/golemwx/sdk/types/message"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// Client 管理单个插件进程，调用方必须 Close
type Client struct {
	callbacks    Callbacks                             // 当前插件配置通知
	services     *Services                             // frame 共享服务集合
	descriptor   *plugintype.Descriptor                // 连接时读取的固定声明
	process      *goplugin.Client                      // 子进程及传输连接
	endpoint     *transport.Endpoint                   // 内部连接
	control      pluginrpc.PluginControlServiceClient  // 控制客户端
	business     pluginrpc.PluginBusinessServiceClient // 业务客户端
	ctx          context.Context                       // 连接级后台生命周期
	cancel       context.CancelFunc                    // 关闭后台应用任务
	mu           sync.Mutex                            // 关闭、初始化与保存占位
	closed       bool                                  // 连接已关闭
	initializing bool                                  // 反向服务已创建
	pending      bool                                  // 自动应用任务占位
	server       *grpc.Server                          // 反向服务
	serveDone    chan struct{}                         // 反向服务退出通知
	updates      chan []byte                           // 至多一个待应用配置
	workerDone   chan struct{}                         // 自动应用任务退出通知
	watchDone    chan struct{}                         // 断连监视退出通知
	closeOnce    sync.Once                             // Close 幂等
	closeErr     error                                 // 首次关闭结果
}

// Open 启动并连接插件，不隐式加载或启用业务
func Open(ctx context.Context, path string, services *Services, callbacks Callbacks) (*Client, error) {
	if err := fault.Context(ctx, "frame.open"); err != nil {
		return nil, err
	}
	if path == "" || services == nil || services.hub == nil {
		return nil, status.Error(codes.InvalidArgument, "插件路径和共享服务集合不能为空")
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("获取 frame 可执行文件位置：%w", err)
	}
	frameDirectory := filepath.Dir(executable)
	if !filepath.IsAbs(path) {
		path = filepath.Join(frameDirectory, path)
	}
	command := exec.Command(path)
	command.Dir = frameDirectory
	process := goplugin.NewClient(&goplugin.ClientConfig{
		HandshakeConfig: transport.Handshake(), Plugins: transport.PluginSet(nil), Cmd: command,
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC}, AutoMTLS: true,
		StartTimeout: 15 * time.Second, GRPCDialOptions: transport.DialOptions(),
		Logger: logging.FrameLogger(),
	})
	stop := context.AfterFunc(ctx, process.Kill)
	defer stop()
	protocol, err := process.Client()
	if err != nil {
		process.Kill()
		return nil, err
	}
	dispensed, err := protocol.Dispense(transport.PluginKey)
	if err != nil {
		process.Kill()
		return nil, err
	}
	endpoint, ok := dispensed.(*transport.Endpoint)
	if !ok {
		process.Kill()
		return nil, fmt.Errorf("插件连接类型不匹配")
	}
	if err := ctx.Err(); err != nil {
		process.Kill()
		return nil, err
	}
	lifetime, cancel := context.WithCancel(context.Background())
	client := &Client{callbacks: callbacks, services: services, process: process, endpoint: endpoint,
		control:  pluginrpc.NewPluginControlServiceClient(endpoint.Connection),
		business: pluginrpc.NewPluginBusinessServiceClient(endpoint.Connection),
		ctx:      lifetime, cancel: cancel, updates: make(chan []byte, 1), workerDone: make(chan struct{}), watchDone: make(chan struct{})}
	descriptor, err := client.Describe(ctx)
	if err != nil {
		cancel()
		process.Kill()
		return nil, err
	}
	client.descriptor = descriptor
	if err := services.hub.Register(&framework.Peer{Descriptor: descriptor, Context: lifetime, Call: client.Capability, Expired: client.LeaseExpired}); err != nil {
		cancel()
		process.Kill()
		return nil, err
	}
	go client.applyUpdates()
	go client.watchConnection()
	return client, nil
}

// call 传播调用方和连接关闭的取消信号，调用预算由调用方 context 决定
func (client *Client) call(ctx context.Context, operation func(context.Context) error) error {
	if err := fault.Context(ctx, "frame.call"); err != nil {
		return err
	}
	request, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(client.ctx, cancel)
	defer stop()
	return fault.Status(operation(request))
}

// Describe 读取公开插件描述
func (client *Client) Describe(ctx context.Context) (descriptor *plugintype.Descriptor, err error) {
	if err := fault.Context(ctx, "frame.describe"); err != nil {
		return nil, err
	}
	if client.descriptor != nil {
		return proto.Clone(client.descriptor).(*plugintype.Descriptor), nil
	}
	err = client.call(ctx, func(ctx context.Context) error {
		response, err := client.control.Describe(ctx, &pluginrpc.DescribeRequest{})
		if err == nil {
			descriptor = response.GetPluginDescriptor()
		}
		return err
	})
	return descriptor, err
}

// Initialize 注册本实例专属反向服务并完成能力注入
func (client *Client) Initialize(ctx context.Context) error {
	if err := fault.Context(ctx, "frame.initialize"); err != nil {
		return err
	}
	client.mu.Lock()
	if client.closed || client.initializing {
		client.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "连接已关闭或已初始化")
	}
	client.initializing = true
	client.serveDone = make(chan struct{})
	done := client.serveDone
	client.mu.Unlock()
	ready := make(chan struct{})
	brokerID := client.endpoint.Broker.NextId()
	go func() {
		defer close(done)
		client.endpoint.Broker.AcceptAndServe(brokerID, func(options []grpc.ServerOption) *grpc.Server {
			server := transport.Server(options)
			client.services.register(server)
			bound := &boundServices{services: client.services, owner: client.descriptor.Metadata.ID}
			sessionserver.Register(server, bound)
			capabilityserver.Register(server, bound)
			frameserver.RegisterConfig(server, client.saveConfig)
			client.mu.Lock()
			client.server = server
			closed := client.closed
			client.mu.Unlock()
			if closed {
				server.Stop()
			}
			close(ready)
			return server
		})
	}()
	select {
	case <-ready:
	case <-done:
		return fmt.Errorf("反向服务无法启动")
	case <-ctx.Done():
		return ctx.Err()
	case <-client.ctx.Done():
		return client.ctx.Err()
	}
	return client.call(ctx, func(ctx context.Context) error {
		_, err := client.control.Initialize(ctx, &pluginrpc.InitializeRequest{BrokerID: brokerID})
		return err
	})
}

// CheckConfig 预检完整配置段，不改变插件运行配置
func (client *Client) CheckConfig(ctx context.Context, data []byte) (changed bool, err error) {
	err = client.call(ctx, func(ctx context.Context) error {
		response, err := client.control.CheckConfig(ctx, &pluginrpc.ConfigRequest{Data: data})
		if err == nil {
			changed = response.GetChanged()
		}
		return err
	})
	return changed, err
}

// ApplyConfig 等待本次配置安装或重载完成
func (client *Client) ApplyConfig(ctx context.Context, data []byte) error {
	changed, err := client.CheckConfig(ctx, data)
	if err != nil {
		return err
	}
	if err := fault.Context(ctx, "frame.apply_config"); err != nil {
		return err
	}
	id := client.descriptor.Metadata.ID
	wasActive := client.services.hub.Active(id)
	if changed || !wasActive {
		client.services.hub.SetActive(id, false)
	}
	err = client.call(ctx, func(ctx context.Context) error {
		_, err := client.control.ApplyConfig(ctx, &pluginrpc.ConfigRequest{Data: data})
		return err
	})
	if err == nil && wasActive {
		client.services.hub.SetActive(id, true)
	} else if err != nil {
		client.services.hub.SetActive(id, false)
	}
	return err
}

// Load 创建加载期资源
func (client *Client) Load(ctx context.Context) error {
	return client.call(ctx, func(ctx context.Context) error {
		_, err := client.control.Load(ctx, &pluginrpc.LoadRequest{})
		return err
	})
}

// Enable 开启插件业务入口
func (client *Client) Enable(ctx context.Context) error {
	if err := fault.Context(ctx, "frame.enable"); err != nil {
		return err
	}
	err := client.call(ctx, func(ctx context.Context) error {
		_, err := client.control.Enable(ctx, &pluginrpc.EnableRequest{})
		return err
	})
	if err == nil {
		client.services.hub.SetActive(client.descriptor.Metadata.ID, true)
	}
	return err
}

// Disable 关闭业务入口并等待在途调用退出
func (client *Client) Disable(ctx context.Context) error {
	if err := fault.Context(ctx, "frame.disable"); err != nil {
		return err
	}
	client.services.hub.SetActive(client.descriptor.Metadata.ID, false)
	return client.call(ctx, func(ctx context.Context) error {
		_, err := client.control.Disable(ctx, &pluginrpc.DisableRequest{})
		return err
	})
}

// Unload 卸载资源，保留进程连接供之后重新加载
func (client *Client) Unload(ctx context.Context) error {
	if err := fault.Context(ctx, "frame.unload"); err != nil {
		return err
	}
	client.services.hub.SetActive(client.descriptor.Metadata.ID, false)
	return client.call(ctx, func(ctx context.Context) error {
		_, err := client.control.Unload(ctx, &pluginrpc.UnloadRequest{})
		return err
	})
}

// Observe 投递独立观察事件
func (client *Client) Observe(ctx context.Context, event *eventtype.Event) error {
	if err := fault.Context(ctx, "frame.observe"); err != nil {
		return err
	}
	if !client.subscribed(event, plugintype.SubscribeModeObserver) {
		return nil
	}
	return client.call(ctx, func(ctx context.Context) error {
		_, err := client.business.Observe(ctx, &pluginrpc.ObserveRequest{Event: event})
		return err
	})
}

// Consume 返回本次是否被成功处理，链继续策略由 frame 路由层决定
func (client *Client) Consume(ctx context.Context, event *eventtype.Event) (handled bool, err error) {
	if err := fault.Context(ctx, "frame.consume"); err != nil {
		return false, err
	}
	if !client.subscribed(event, plugintype.SubscribeModeConsumer) {
		return false, nil
	}
	if target := eventConversation(event); target != "" {
		if holder := client.services.SessionHolder(target); holder != "" && holder != client.descriptor.Metadata.ID {
			return false, nil
		}
	}
	err = client.call(ctx, func(ctx context.Context) error {
		response, err := client.business.Consume(ctx, &pluginrpc.ConsumeRequest{Event: event})
		if err == nil {
			handled = response.GetHandled()
		}
		return err
	})
	return handled, err
}

// eventConversation 从业务载荷提取会话，无聊天会话的事件返回空字符串
func eventConversation(event *eventtype.Event) string {
	switch event.GetData().(type) {
	case *eventtype.Event_Message:
		message := event.GetMessage()
		if conversation := message.GetSystem().GetRevoke().GetConversation(); conversation != "" {
			return conversation
		}
		if conversation := message.GetSystem().GetPat().GetConversation(); conversation != "" {
			return conversation
		}
		if message.GetDirection() == messagetype.DirectionOutbound {
			return message.GetReceiver().GetUsername()
		}
		return message.GetSender().GetUsername()
	case *eventtype.Event_ChatroomJoined:
		return event.GetChatroomJoined().GetChatroom().GetUsername()
	case *eventtype.Event_ChatroomLeft:
		return event.GetChatroomLeft().GetChatroom().GetUsername()
	case *eventtype.Event_ChatroomUpdated:
		updated := event.GetChatroomUpdated()
		if target := updated.GetAfter().GetUsername(); target != "" {
			return target
		}
		return updated.GetBefore().GetUsername()
	case *eventtype.Event_ChatroomMemberJoined:
		return event.GetChatroomMemberJoined().GetChatroom()
	case *eventtype.Event_ChatroomMemberLeft:
		return event.GetChatroomMemberLeft().GetChatroom()
	case *eventtype.Event_ChatroomMemberUpdated:
		return event.GetChatroomMemberUpdated().GetChatroom()
	case *eventtype.Event_ChatroomAnnouncementUpdated:
		return event.GetChatroomAnnouncementUpdated().GetChatroom()
	default:
		return ""
	}
}

// Command 执行已路由的唯一命令，返回帮助文本
func (client *Client) Command(ctx context.Context, invocation *commandtype.Invocation) (text string, err error) {
	err = client.call(ctx, func(ctx context.Context) error {
		response, err := client.business.Command(ctx, &pluginrpc.CommandRequest{Invocation: invocation})
		if err == nil {
			text = response.GetText()
		}
		return err
	})
	return text, err
}

// saveConfig 只保存本连接所属插件的内容，排队后立即返回
func (client *Client) saveConfig(ctx context.Context, data []byte) error {
	if client.callbacks.SaveConfig == nil {
		return status.Error(codes.FailedPrecondition, "frame 未提供配置保存入口")
	}
	client.mu.Lock()
	if client.closed || client.pending {
		client.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "配置正在应用或连接已关闭")
	}
	client.pending = true
	client.mu.Unlock()
	queued := false
	defer func() {
		if !queued {
			client.mu.Lock()
			client.pending = false
			client.mu.Unlock()
		}
	}()
	if err := client.callbacks.SaveConfig(ctx, bytes.Clone(data)); err != nil {
		return err
	}
	client.updates <- bytes.Clone(data)
	queued = true
	return nil
}

// applyUpdates 在保存响应之外完成应用，防止等待当前命令导致死锁
func (client *Client) applyUpdates() {
	defer close(client.workerDone)
	for {
		select {
		case <-client.ctx.Done():
			return
		case data := <-client.updates:
			ctx, cancel := context.WithTimeout(client.ctx, 30*time.Second)
			var err error
			if client.callbacks.BeforeApply != nil {
				err = fault.Protect("config.before_apply", func() error { return client.callbacks.BeforeApply(ctx) })
			}
			if err == nil {
				err = client.ApplyConfig(ctx, data)
			}
			cancel()
			if err != nil && client.ctx.Err() == nil {
				cleanup, release := context.WithTimeout(client.ctx, 10*time.Second)
				_, cancelErr := client.control.CancelConfig(cleanup, &pluginrpc.CancelConfigRequest{Data: data})
				release()
				if cancelErr != nil {
					slog.Error("插件配置候选未能释放，需重试应用或关闭插件", "error", cancelErr)
				}
			}
			client.mu.Lock()
			client.pending = false
			client.mu.Unlock()
			if client.callbacks.AfterApply != nil {
				applicationError := err
				if callbackError := fault.Protect("config.after_apply", func() error { client.callbacks.AfterApply(applicationError); return nil }); callbackError != nil {
					slog.Error("配置应用通知失败", "error", callbackError)
				}
			} else if err != nil {
				slog.Error("插件配置已保存但应用失败", "error", err)
			}
		}
	}
}

// Close 停止应用任务、尝试卸载并结束子进程，重复调用返回首次结果
func (client *Client) Close() error {
	client.closeOnce.Do(func() {
		client.mu.Lock()
		client.closed = true
		server, serveDone := client.server, client.serveDone
		client.mu.Unlock()
		client.cancel()
		client.services.hub.Remove(client.descriptor.Metadata.ID)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, err := client.control.Unload(ctx, &pluginrpc.UnloadRequest{})
		cancel()
		client.closeErr = fault.Status(err)
		if server != nil {
			server.Stop()
		}
		client.process.Kill()
		<-client.workerDone
		<-client.watchDone
		if serveDone != nil {
			<-serveDone
		}
	})
	return client.closeErr
}

// subscribed 在 frame 侧先筛选，不匹配时不发起跨进程调用
func (client *Client) subscribed(event *eventtype.Event, mode plugintype.SubscribeMode) bool {
	if event == nil || client.descriptor == nil {
		return false
	}
	for _, subscription := range client.descriptor.Subscriptions {
		if subscription.Mode == mode && topic.Match(subscription.Topic, event.Topic) {
			return true
		}
	}
	return false
}

// Capability 调用该插件实际提供的能力，供共享索引转发使用
func (client *Client) Capability(ctx context.Context, request *capabilitytype.Request) (result *capabilitytype.Result, err error) {
	err = client.call(ctx, func(ctx context.Context) error {
		response, err := client.business.Capability(ctx, &pluginrpc.CapabilityRequest{Request: request})
		if err == nil {
			result = response.GetResult()
		}
		return err
	})
	return result, err
}

// LeaseExpired 向原持有插件发送专属通知，不进入事件队列
func (client *Client) LeaseExpired(ctx context.Context, lease *sessiontype.Lease) error {
	return client.call(ctx, func(ctx context.Context) error {
		_, err := client.business.LeaseExpired(ctx, &pluginrpc.LeaseExpiredRequest{Lease: lease})
		return err
	})
}

// watchConnection 使用 go-plugin 的进程退出通知撤销租约，不轮询或猜测连接状态
func (client *Client) watchConnection() {
	defer close(client.watchDone)
	select {
	case <-client.endpoint.Context.Done():
		client.cancel()
		client.services.hub.SetActive(client.descriptor.Metadata.ID, false)
	case <-client.ctx.Done():
	}
}
