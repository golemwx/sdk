// Package framework 管理同一 frame 内的插件能力索引与会话租约
package framework

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/golemwx/sdk/capability"
	"github.com/golemwx/sdk/internal/fault"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// Peer 绑定一个真实连接，调用方身份不能由请求自行填写
type Peer struct {
	Descriptor *plugintype.Descriptor                                                         // 固定声明
	Context    context.Context                                                                // 连接生命周期
	Call       func(context.Context, *capabilitytype.Request) (*capabilitytype.Result, error) // 提供者调用
	Expired    func(context.Context, *sessiontype.Lease) error                                // 到期通知
	active     bool                                                                           // 是否允许接收业务
}

// Hub 由 frame 的共享服务集合持有，锁只保护索引和租约状态
type Hub struct {
	mu        sync.Mutex              // 多个插件的实际并发调用
	peers     map[string]*Peer        // 按插件 ID 绑定连接
	providers map[string]string       // 全局能力名到唯一胜者
	leases    map[string]*leaseRecord // 按联系人保存唯一租约
	byID      map[string]*leaseRecord // 续期和释放入口
}

// New 创建一个部署范围的框架服务，不启动常驻 goroutine
func New() *Hub {
	return &Hub{peers: make(map[string]*Peer), providers: make(map[string]string), leases: make(map[string]*leaseRecord), byID: make(map[string]*leaseRecord)}
}

// Register 绑定连接并重建全局能力映射，重复名称警告且保留高优先级者
func (hub *Hub) Register(peer *Peer) error {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	id := peer.Descriptor.GetMetadata().GetID()
	if id == "" || hub.peers[id] != nil {
		return status.Error(codes.AlreadyExists, "插件身份为空或已经连接")
	}
	peer.Descriptor = proto.Clone(peer.Descriptor).(*plugintype.Descriptor)
	hub.peers[id] = peer
	hub.reindex()
	return nil
}

// reindex 在持锁时确定稳定胜者，不根据调用失败临时改投其他提供者
func (hub *Hub) reindex() {
	clear(hub.providers)
	for id, peer := range hub.peers {
		for _, spec := range peer.Descriptor.Capabilities {
			previous := hub.providers[spec.Name]
			if previous == "" {
				hub.providers[spec.Name] = id
				continue
			}
			winner := previous
			priority, oldPriority := peer.Descriptor.Metadata.Priority, hub.peers[previous].Descriptor.Metadata.Priority
			if priority < oldPriority || priority == oldPriority && id < previous {
				winner = id
				hub.providers[spec.Name] = id
			}
			slog.Warn("插件全局能力名重复，保留优先级高的提供者", "capability", spec.Name, "first", previous, "second", id, "selected", winner)
		}
	}
}

// SetActive 关闭路由时同时撤销该插件的租约，不发送到期通知
func (hub *Hub) SetActive(id string, active bool) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if peer := hub.peers[id]; peer != nil {
		peer.active = active
	}
	if !active {
		for _, record := range hub.leases {
			if record.owner == id {
				hub.removeLease(record)
			}
		}
	}
}

// Active 读取真实业务路由状态
func (hub *Hub) Active(id string) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return hub.available(id)
}

// available 在持锁时确认连接和启用状态
func (hub *Hub) available(id string) bool {
	peer := hub.peers[id]
	return peer != nil && peer.active && peer.Context.Err() == nil
}

// Remove 撤销连接及租约并重建全局能力映射
func (hub *Hub) Remove(id string) {
	hub.SetActive(id, false)
	hub.mu.Lock()
	defer hub.mu.Unlock()
	delete(hub.peers, id)
	hub.reindex()
}

// Call 选择固定胜者并在锁外执行，失败不自动重试其他提供者
func (hub *Hub) Call(ctx context.Context, caller string, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	return hub.call(ctx, caller, request, true)
}

// CallHost 由 Frame 自身调用全局能力，不伪造插件调用者身份
func (hub *Hub) CallHost(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	return hub.call(ctx, "", request, false)
}

// call 统一执行插件与宿主的全局能力调用
func (hub *Hub) call(ctx context.Context, caller string, request *capabilitytype.Request, requireCaller bool) (*capabilitytype.Result, error) {
	if err := fault.Context(ctx, "capability.call"); err != nil {
		return nil, err
	}
	if request == nil || strings.TrimSpace(request.Name) == "" || request.Format == "" {
		return nil, status.Error(codes.InvalidArgument, "能力名称和载荷格式不能为空")
	}
	if len(request.Payload) > capability.MaxPayloadBytes {
		return nil, status.Error(codes.ResourceExhausted, "能力请求载荷过大")
	}
	hub.mu.Lock()
	id := hub.providers[request.Name]
	peer := hub.peers[id]
	allowed := !requireCaller || hub.available(caller)
	ready := hub.available(id)
	hub.mu.Unlock()
	if requireCaller && !allowed {
		return nil, status.Error(codes.FailedPrecondition, "调用插件未启用或连接已关闭")
	}
	if peer == nil {
		return nil, status.Error(codes.NotFound, "没有插件提供此全局能力")
	}
	if requireCaller && id == caller {
		return nil, status.Error(codes.InvalidArgument, "不能通过跨插件路由调用自身能力")
	}
	if !ready {
		return nil, status.Error(codes.FailedPrecondition, "能力提供者未启用或正在重载")
	}
	requestContext, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(peer.Context, cancel)
	defer stop()
	result, err := peer.Call(requestContext, request)
	if err != nil {
		return nil, err
	}
	if result == nil || result.Format == "" {
		return nil, status.Error(codes.Internal, "能力提供者返回了无效结果")
	}
	if len(result.Payload) > capability.MaxPayloadBytes {
		return nil, status.Error(codes.ResourceExhausted, "能力结果载荷过大")
	}
	return result, nil
}
