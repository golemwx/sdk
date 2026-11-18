package framework

import (
	"context"
	"crypto/rand"
	"log/slog"
	"strings"
	"time"

	"github.com/golemwx/sdk/internal/fault"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// leaseRecord 保存 frame 唯一的租约事实和到期定时器
type leaseRecord struct {
	value *sessiontype.Lease // 公共租约值
	owner string             // 绑定连接的插件身份
	peer  *Peer              // 签发时的真实连接，避免通知同 ID 的新进程
	timer *time.Timer        // 当前到期任务
}

// Acquire 对联系人或整个群申请独占租约，已有有效租约直接失败
func (hub *Hub) Acquire(ctx context.Context, owner, target string, ttl time.Duration) (*sessiontype.Lease, error) {
	if err := fault.Context(ctx, "session.acquire"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(target) == "" || ttl <= 0 {
		return nil, status.Error(codes.InvalidArgument, "联系人和正数租约时长不能为空")
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if !hub.available(owner) {
		return nil, status.Error(codes.FailedPrecondition, "插件未启用或正在停止")
	}
	if current := hub.leases[target]; current != nil {
		if time.Now().Before(current.value.ExpiresAt.AsTime()) {
			return nil, status.Error(codes.AlreadyExists, "该联系人已有有效会话租约")
		}
		hub.removeLease(current)
		go hub.notifyExpired(current)
	}
	record := &leaseRecord{owner: owner, peer: hub.peers[owner], value: &sessiontype.Lease{ID: rand.Text(), Target: target}}
	hub.leases[target] = record
	hub.byID[record.value.ID] = record
	hub.schedule(record, ttl)
	return proto.Clone(record.value).(*sessiontype.Lease), nil
}

// schedule 在持锁时从当前时间重新安排到期任务，旧任务不能删除续期后的租约
func (hub *Hub) schedule(record *leaseRecord, ttl time.Duration) {
	if record.timer != nil {
		record.timer.Stop()
	}
	expires := time.Now().Add(ttl)
	record.value.ExpiresAt = timestamppb.New(expires)
	record.timer = time.AfterFunc(ttl, func() {
		hub.mu.Lock()
		current := hub.byID[record.value.ID]
		if current != record || !record.value.ExpiresAt.AsTime().Equal(expires) {
			hub.mu.Unlock()
			return
		}
		hub.removeLease(record)
		hub.mu.Unlock()
		hub.notifyExpired(record)
	})
}

// Renew 仅原持有插件可显式续租，消息消费不会调用该方法
func (hub *Hub) Renew(ctx context.Context, owner, id string, ttl time.Duration) (*sessiontype.Lease, error) {
	if err := fault.Context(ctx, "session.renew"); err != nil {
		return nil, err
	}
	if ttl <= 0 {
		return nil, status.Error(codes.InvalidArgument, "续租时长必须为正数")
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	record, err := hub.ownedLease(owner, id)
	if err != nil {
		return nil, err
	}
	hub.schedule(record, ttl)
	return proto.Clone(record.value).(*sessiontype.Lease), nil
}

// ownedLease 在持锁时检查所属连接及期限，过期后不能续租或释放
func (hub *Hub) ownedLease(owner, id string) (*leaseRecord, error) {
	if !hub.available(owner) {
		return nil, status.Error(codes.FailedPrecondition, "插件未启用或连接已关闭")
	}
	record := hub.byID[id]
	if record == nil || !time.Now().Before(record.value.ExpiresAt.AsTime()) {
		return nil, status.Error(codes.NotFound, "租约不存在或已经到期")
	}
	if record.owner != owner {
		return nil, status.Error(codes.PermissionDenied, "不能操作其他插件的租约")
	}
	return record, nil
}

// Release 主动释放租约，不发送到期通知
func (hub *Hub) Release(ctx context.Context, owner, id string) error {
	if err := fault.Context(ctx, "session.release"); err != nil {
		return err
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	record, err := hub.ownedLease(owner, id)
	if err != nil {
		return err
	}
	hub.removeLease(record)
	return nil
}

// removeLease 在持锁时删除事实，不保留到期后的排他资格
func (hub *Hub) removeLease(record *leaseRecord) {
	record.timer.Stop()
	delete(hub.leases, record.value.Target)
	delete(hub.byID, record.value.ID)
}

// Holder 返回普通消费者应投递的持有插件，不影响观察者或命令
func (hub *Hub) Holder(target string) string {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	record := hub.leases[target]
	if record == nil || !hub.available(record.owner) || !time.Now().Before(record.value.ExpiresAt.AsTime()) {
		return ""
	}
	return record.owner
}

// notifyExpired 在租约已删除且锁外通知原持有者，失败写日志且不重试
func (hub *Hub) notifyExpired(record *leaseRecord) {
	hub.mu.Lock()
	peer := hub.peers[record.owner]
	allowed := peer == record.peer && hub.available(record.owner)
	hub.mu.Unlock()
	if !allowed || peer == nil || !peer.Descriptor.LeaseExpirationHandler {
		return
	}
	ctx, cancel := context.WithTimeout(peer.Context, 10*time.Second)
	defer cancel()
	if err := peer.Expired(ctx, proto.Clone(record.value).(*sessiontype.Lease)); err != nil {
		slog.Warn("插件租约到期通知失败", "plugin_id", record.owner, "lease_id", record.value.ID, "error", err)
	}
}
