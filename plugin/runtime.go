package plugin

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/golemwx/sdk/capability"
	"github.com/golemwx/sdk/internal/command"
	"github.com/golemwx/sdk/internal/fault"
	"github.com/golemwx/sdk/topic"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	commandtype "github.com/golemwx/sdk/types/command"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// cleanupTimeout 限制独立清理回调的执行预算
const cleanupTimeout = 10 * time.Second

// runtime 管理单个插件实例及其控制流程
type runtime struct {
	instance    Plugin                                          // 插件实现
	descriptor  *plugintype.Descriptor                          // 固定声明
	config      configHandle                                    // 唯一配置句柄
	commands    *command.Set                                    // 不可变命令类型
	connect     func(context.Context, uint32) (bindings, error) // 反向连接构造
	connection  bindings                                        // 已注入连接
	mu          sync.Mutex                                      // 状态与入口计数
	controlling bool                                            // 串行控制操作
	initialized bool                                            // 连接已初始化
	configReady bool                                            // 正式配置已安装
	loaded      bool                                            // 加载期资源已就绪
	enabled     bool                                            // 允许业务进入
	needsStop   bool                                            // 尚需完成 OnDisable
	attempted   bool                                            // 已尝试过资源加载
	fault       bool                                            // 存在生命周期故障
	active      int                                             // 实际尚未返回的调用数
	drained     chan struct{}                                   // 当前业务排空通知
	cancel      context.CancelFunc                              // 启用期取消入口
}

// newRuntime 检查插件声明，不调用任何宿主能力
func newRuntime(instance Plugin) (*runtime, error) {
	config, err := discover(instance)
	if err != nil {
		return nil, err
	}
	for _, pair := range [][2]string{{"OnLoad", "OnUnload"}, {"OnEnable", "OnDisable"}} {
		_, first := reflectMethod(instance, pair[0])
		_, second := reflectMethod(instance, pair[1])
		if first != second {
			return nil, fmt.Errorf("生命周期方法 %s 与 %s 必须成对实现", pair[0], pair[1])
		}
	}
	if _, exists := reflectMethod(instance, "OnLoad"); exists {
		if _, ok := instance.(Lifecycle); !ok {
			return nil, fmt.Errorf("OnLoad/OnUnload 的签名必须匹配 Lifecycle")
		}
	}
	if _, exists := reflectMethod(instance, "OnEnable"); exists {
		if _, ok := instance.(EnableLifecycle); !ok {
			return nil, fmt.Errorf("OnEnable/OnDisable 的签名必须匹配 EnableLifecycle")
		}
	}
	_, declaresCapabilities := reflectMethod(instance, "Capabilities")
	_, handlesCapabilities := reflectMethod(instance, "OnCapability")
	if declaresCapabilities || handlesCapabilities {
		if _, ok := instance.(CapabilityProvider); !ok {
			return nil, status.Error(codes.InvalidArgument, "Capabilities 与 OnCapability 必须成对匹配 CapabilityProvider 签名")
		}
	}
	if _, exists := reflectMethod(instance, "OnLeaseExpired"); exists {
		if _, ok := instance.(LeaseExpirationHandler); !ok {
			return nil, status.Error(codes.InvalidArgument, "OnLeaseExpired 签名必须匹配 LeaseExpirationHandler")
		}
	}
	runtime := &runtime{instance: instance, config: config, drained: make(chan struct{})}
	close(runtime.drained)
	err = fault.Protect("plugin.describe", func() error {
		metadata := instance.Metadata()
		if metadata == nil || !validPluginID(metadata.ID) {
			return status.Error(codes.InvalidArgument, "插件 ID 无效")
		}
		runtime.descriptor = &plugintype.Descriptor{Metadata: proto.Clone(metadata).(*plugintype.Metadata)}
		_, runtime.descriptor.LeaseExpirationHandler = instance.(LeaseExpirationHandler)
		if provider, ok := instance.(CapabilityProvider); ok {
			seen := make(map[string]bool)
			for _, spec := range provider.Capabilities() {
				if spec == nil || spec.Name == "" || seen[spec.Name] {
					return status.Error(codes.InvalidArgument, "全局能力名不能为空或重复")
				}
				seen[spec.Name] = true
				runtime.descriptor.Capabilities = append(runtime.descriptor.Capabilities, proto.Clone(spec).(*capabilitytype.Spec))
			}
		}
		if provider, ok := instance.(CommandProvider); ok {
			commands, err := command.NewSet(provider.Commands())
			if err != nil {
				return err
			}
			runtime.commands = commands
			runtime.descriptor.Commands = commands.Schema()
		}
		if subscriber, ok := instance.(Subscriber); ok {
			seen := make(map[string]bool)
			for _, subscription := range subscriber.Subscriptions() {
				if subscription == nil || subscription.Topic == "" {
					return fmt.Errorf("订阅主题不能为空")
				}
				switch subscription.Mode {
				case plugintype.SubscribeModeObserver:
					if _, ok := instance.(Observer); !ok {
						return fmt.Errorf("观察订阅需要实现 OnObserve")
					}
				case plugintype.SubscribeModeConsumer:
					if _, ok := instance.(Consumer); !ok {
						return fmt.Errorf("消费订阅需要实现 OnConsume")
					}
				default:
					return fmt.Errorf("未知订阅模式")
				}
				key := fmt.Sprintf("%d:%s", subscription.Mode, subscription.Topic)
				if !seen[key] {
					runtime.descriptor.Subscriptions = append(runtime.descriptor.Subscriptions, proto.Clone(subscription).(*plugintype.Subscription))
					seen[key] = true
				}
			}
		}
		if config != nil {
			runtime.descriptor.HasConfig = true
			runtime.descriptor.DefaultConfig = config.defaultTOML()
		}
		return nil
	})
	return runtime, err
}

// Describe 返回不可变声明的独立副本
func (runtime *runtime) Describe(ctx context.Context) (*plugintype.Descriptor, error) {
	if err := fault.Context(ctx, "plugin.describe"); err != nil {
		return nil, err
	}
	return proto.Clone(runtime.descriptor).(*plugintype.Descriptor), nil
}

// control 占用串行控制入口，用户代码始终在锁外执行
func (runtime *runtime) control(ctx context.Context, operation func() error) error {
	if err := fault.Context(ctx, "plugin.control"); err != nil {
		return err
	}
	runtime.mu.Lock()
	if runtime.controlling {
		runtime.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "另一个控制操作正在执行")
	}
	runtime.controlling = true
	runtime.mu.Unlock()
	defer func() {
		runtime.mu.Lock()
		runtime.controlling = false
		runtime.mu.Unlock()
	}()
	return operation()
}

// Initialize 绑定反向调用通道，不执行资源生命周期
func (runtime *runtime) Initialize(ctx context.Context, brokerID uint32) error {
	return runtime.control(ctx, func() error {
		if runtime.initialized || runtime.connect == nil {
			return status.Error(codes.FailedPrecondition, "初始化状态无效")
		}
		connection, err := runtime.connect(ctx, brokerID)
		if err != nil {
			return err
		}
		if err := inject(runtime.instance, connection); err != nil {
			if connection.closer != nil {
				_ = connection.closer.Close()
			}
			return err
		}
		runtime.connection = connection
		if runtime.config != nil {
			runtime.config.bind(func(ctx context.Context, data []byte) error {
				runtime.mu.Lock()
				allowed := runtime.enabled && !runtime.controlling
				runtime.mu.Unlock()
				if !allowed || connection.save == nil {
					return status.Error(codes.FailedPrecondition, "当前阶段不允许提交配置")
				}
				return connection.save(ctx, data)
			})
		}
		runtime.initialized = true
		return nil
	})
}

// CheckConfig 仅校验配置，不改变生命周期
func (runtime *runtime) CheckConfig(ctx context.Context, data []byte) (bool, error) {
	if err := fault.Context(ctx, "config.check"); err != nil {
		return false, err
	}
	if runtime.config == nil {
		return false, status.Error(codes.FailedPrecondition, "插件未声明配置")
	}
	return runtime.config.check(data)
}

// CancelConfig 在应用尚未开始时释放候选，不能打断正在运行的控制流程
func (runtime *runtime) CancelConfig(ctx context.Context, data []byte) error {
	return runtime.control(ctx, func() error {
		if runtime.config == nil {
			return status.Error(codes.FailedPrecondition, "插件未声明配置")
		}
		return runtime.config.abandon(data)
	})
}

// begin 在入口开放时登记一个实际业务调用
func (runtime *runtime) begin(ctx context.Context) (func(), error) {
	if err := fault.Context(ctx, "plugin.call"); err != nil {
		return nil, err
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if !runtime.enabled || runtime.fault || runtime.controlling {
		return nil, status.Error(codes.FailedPrecondition, "插件未启用或正在停止")
	}
	if runtime.active == 0 {
		runtime.drained = make(chan struct{})
	}
	runtime.active++
	return func() {
		runtime.mu.Lock()
		defer runtime.mu.Unlock()
		runtime.active--
		if runtime.active == 0 {
			close(runtime.drained)
		}
	}, nil
}

// subscribed 按层级主题与模式判断订阅，多条命中也只执行一次
func (runtime *runtime) subscribed(event *eventtype.Event, mode plugintype.SubscribeMode) bool {
	if event == nil {
		return false
	}
	for _, subscription := range runtime.descriptor.Subscriptions {
		if subscription.Mode == mode && topic.Match(subscription.Topic, event.Topic) {
			return true
		}
	}
	return false
}

// Observe 执行独立观察回调
func (runtime *runtime) Observe(ctx context.Context, event *eventtype.Event) error {
	done, err := runtime.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	if !runtime.subscribed(event, plugintype.SubscribeModeObserver) {
		return status.Error(codes.InvalidArgument, "未声明此观察订阅")
	}
	return fault.Protect("plugin.observe", func() error {
		runtime.instance.(Observer).OnObserve(ctx, event)
		return nil
	})
}

// Consume 执行消费者回调并报告处理结果
func (runtime *runtime) Consume(ctx context.Context, event *eventtype.Event) (handled bool, err error) {
	done, err := runtime.begin(ctx)
	if err != nil {
		return false, err
	}
	defer done()
	if !runtime.subscribed(event, plugintype.SubscribeModeConsumer) {
		return false, status.Error(codes.InvalidArgument, "未声明此消费订阅")
	}
	err = fault.Protect("plugin.consume", func() error {
		handled = runtime.instance.(Consumer).OnConsume(ctx, event)
		return nil
	})
	return handled, err
}

// Command 执行本次命令，保持参数对象彼此独立
func (runtime *runtime) Command(ctx context.Context, invocation *commandtype.Invocation) (text string, err error) {
	done, err := runtime.begin(ctx)
	if err != nil {
		return "", err
	}
	defer done()
	if runtime.commands == nil {
		return "", status.Error(codes.NotFound, "插件未声明命令")
	}
	err = fault.Protect("plugin.command", func() error {
		text, err = runtime.commands.Run(ctx, invocation, runtime.instance)
		return err
	})
	return text, err
}

// Capability 将能力处理纳入同一启用入口及真实回调排空计数
func (runtime *runtime) Capability(ctx context.Context, request *capabilitytype.Request) (result *capabilitytype.Result, err error) {
	done, err := runtime.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	if request == nil || request.Name == "" || request.Format == "" {
		return nil, status.Error(codes.InvalidArgument, "能力名称和载荷格式不能为空")
	}
	if len(request.Payload) > capability.MaxPayloadBytes {
		return nil, status.Error(codes.ResourceExhausted, "能力请求载荷过大")
	}
	declared := false
	for _, spec := range runtime.descriptor.Capabilities {
		declared = declared || spec.Name == request.Name
	}
	if !declared {
		return nil, status.Error(codes.NotFound, "插件未声明此全局能力")
	}
	err = fault.Protect("plugin.capability", func() error {
		result, err = runtime.instance.(CapabilityProvider).OnCapability(ctx, request)
		return err
	})
	if err == nil && (result == nil || result.Format == "") {
		err = status.Error(codes.Internal, "能力结果缺少载荷格式")
	}
	if err == nil && len(result.Payload) > capability.MaxPayloadBytes {
		err = status.Error(codes.ResourceExhausted, "能力结果载荷过大")
	}
	return result, err
}

// LeaseExpired 直接通知原持有插件，不经过普通事件和消费者链
func (runtime *runtime) LeaseExpired(ctx context.Context, lease *sessiontype.Lease) error {
	done, err := runtime.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	handler, ok := runtime.instance.(LeaseExpirationHandler)
	if !ok {
		return status.Error(codes.Unimplemented, "插件未实现租约到期回调")
	}
	if lease == nil || lease.ID == "" || lease.Target == "" {
		return status.Error(codes.InvalidArgument, "租约通知缺少标识或目标")
	}
	return fault.Protect("plugin.lease_expired", func() error { return handler.OnLeaseExpired(ctx, lease) })
}
