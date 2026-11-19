// Package plugin 提供插件声明、配置与进程启动入口
package plugin

import (
	"context"

	capabilitytype "github.com/golemwx/sdk/types/capability"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
)

// Plugin 提供固定元数据
type Plugin interface {
	Metadata() *plugintype.Metadata
}

// Lifecycle 管理加载期资源
type Lifecycle interface {
	OnLoad(ctx context.Context) error
	OnUnload(ctx context.Context) error
}

// EnableLifecycle 管理启用期工作
type EnableLifecycle interface {
	OnEnable(ctx context.Context) error
	OnDisable(ctx context.Context) error
}

// Subscriber 声明事件主题与订阅模式
type Subscriber interface {
	Subscriptions() []*plugintype.Subscription
}

// Observer 接收独立观察投递
type Observer interface {
	OnObserve(ctx context.Context, event *eventtype.Event)
}

// Consumer 参与消费者链并报告是否处理
type Consumer interface {
	OnConsume(ctx context.Context, event *eventtype.Event) bool
}

// CommandProvider 提供结构体命令声明
type CommandProvider interface {
	Commands() any
}

// CapabilityProvider 声明并处理本插件提供的全局能力
type CapabilityProvider interface {
	Capabilities() []*capabilitytype.Spec
	OnCapability(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error)
}

// LeaseExpirationHandler 接收专属到期通知，不需要声明事件订阅
//
// 通知前租约已经失效，回调可重新 Acquire，不会阻止其他插件申请
type LeaseExpirationHandler interface {
	OnLeaseExpired(ctx context.Context, lease *sessiontype.Lease) error
}
