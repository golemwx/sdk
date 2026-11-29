package framework

import (
	"context"
	"sync"
	"testing"
	"time"

	capabilitytype "github.com/golemwx/sdk/types/capability"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// addPeer 在测试中装配共享服务使用的实际连接契约
func addPeer(test *testing.T, hub *Hub, id string, priority int32, name string, expired chan *sessiontype.Lease) {
	test.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	test.Cleanup(func() { cancel(); hub.Remove(id) })
	peer := &Peer{Context: ctx, Descriptor: &plugintype.Descriptor{Metadata: &plugintype.Metadata{ID: id, Priority: priority}, LeaseExpirationHandler: expired != nil},
		Call: func(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
			return &capabilitytype.Result{Format: "text/plain", Payload: []byte(id)}, nil
		},
		Expired: func(ctx context.Context, lease *sessiontype.Lease) error { expired <- lease; return nil }}
	if name != "" {
		peer.Descriptor.Capabilities = []*capabilitytype.Spec{{Name: name}}
	}
	if err := hub.Register(peer); err != nil {
		test.Fatal(err)
	}
	hub.SetActive(id, true)
}

// TestLeaseOwnership 验证整群目标、显式续租、越权拒绝及禁用清理
func TestLeaseOwnership(test *testing.T) {
	hub := New()
	addPeer(test, hub, "game", 0, "", nil)
	addPeer(test, hub, "other", 0, "", nil)
	ctx := context.Background()
	lease, err := hub.Acquire(ctx, "game", "room@chatroom", time.Hour)
	if err != nil {
		test.Fatal(err)
	}
	if hub.Holder("room@chatroom") != "game" || hub.Holder("member") != "" {
		test.Fatal("租约应作用于群联系人，而不是某个群成员")
	}
	if _, err := hub.Acquire(ctx, "other", "room@chatroom", time.Hour); status.Code(err) != codes.AlreadyExists {
		test.Fatalf("不能抢占有效租约：%v", err)
	}
	if _, err := hub.Renew(ctx, "other", lease.ID, time.Hour); status.Code(err) != codes.PermissionDenied {
		test.Fatalf("不能续期其他插件租约：%v", err)
	}
	if err := hub.Release(ctx, "other", lease.ID); status.Code(err) != codes.PermissionDenied {
		test.Fatalf("不能释放其他插件租约：%v", err)
	}
	renewed, err := hub.Renew(ctx, "game", lease.ID, 2*time.Hour)
	if err != nil || renewed.ID != lease.ID || !renewed.ExpiresAt.AsTime().After(lease.ExpiresAt.AsTime()) {
		test.Fatalf("显式续租失败：%v %v", renewed, err)
	}
	lease.Target = "mutated"
	if hub.Holder("room@chatroom") != "game" {
		test.Fatal("公开租约副本不能修改 frame 事实")
	}
	hub.SetActive("game", false)
	if hub.Holder("room@chatroom") != "" {
		test.Fatal("禁用应撤销租约")
	}
	if _, err := hub.Acquire(ctx, "other", "room@chatroom", time.Hour); err != nil {
		test.Fatal(err)
	}
}

// TestLeaseExpiry 验证到期先释放独占资格，再只通知持有者且不自动续期
func TestLeaseExpiry(test *testing.T) {
	hub := New()
	expired := make(chan *sessiontype.Lease, 2)
	addPeer(test, hub, "holder", 0, "", expired)
	addPeer(test, hub, "other", 0, "", nil)
	lease, err := hub.Acquire(context.Background(), "holder", "room", 30*time.Millisecond)
	if err != nil {
		test.Fatal(err)
	}
	select {
	case notice := <-expired:
		if notice.ID != lease.ID || hub.Holder("room") != "" {
			test.Fatal("通知时旧租约必须已经失效")
		}
	case <-time.After(5 * time.Second):
		test.Fatal("缺少到期通知")
	}
	if _, err := hub.Renew(context.Background(), "holder", lease.ID, time.Hour); status.Code(err) != codes.NotFound {
		test.Fatalf("过期租约不可复活：%v", err)
	}
	next, err := hub.Acquire(context.Background(), "other", "room", time.Hour)
	if err != nil {
		test.Fatal(err)
	}
	if err := hub.Release(context.Background(), "other", next.ID); err != nil {
		test.Fatal(err)
	}
	select {
	case <-expired:
		test.Fatal("主动释放不应发到期通知")
	default:
	}
}

// TestConcurrentAcquire 验证不同插件同时申请同一联系人只能成功一个
func TestConcurrentAcquire(test *testing.T) {
	hub := New()
	addPeer(test, hub, "one", 0, "", nil)
	addPeer(test, hub, "two", 0, "", nil)
	start, results := make(chan struct{}), make(chan error, 2)
	var group sync.WaitGroup
	for _, owner := range []string{"one", "two"} {
		group.Go(func() { <-start; _, err := hub.Acquire(context.Background(), owner, "room", time.Hour); results <- err })
	}
	close(start)
	group.Wait()
	close(results)
	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if status.Code(err) != codes.AlreadyExists {
			test.Fatal(err)
		}
	}
	if succeeded != 1 {
		test.Fatalf("成功数 %d，预期 1", succeeded)
	}
}

// TestRenewStopsOldExpiry 验证显式续租后旧期限不会发通知或移除新租约
func TestRenewStopsOldExpiry(test *testing.T) {
	hub := New()
	expired := make(chan *sessiontype.Lease, 1)
	addPeer(test, hub, "holder", 0, "", expired)
	lease, err := hub.Acquire(context.Background(), "holder", "room", 50*time.Millisecond)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := hub.Renew(context.Background(), "holder", lease.ID, time.Hour); err != nil {
		test.Fatal(err)
	}
	select {
	case <-expired:
		test.Fatal("旧期限不能终止续租后的租约")
	case <-time.After(100 * time.Millisecond):
	}
	if hub.Holder("room") != "holder" {
		test.Fatal("续租后必须继续独占")
	}
}

// TestExpiredLeaseDoesNotReachReplacement 验证旧连接的通知不会误投同 ID 的新进程
func TestExpiredLeaseDoesNotReachReplacement(test *testing.T) {
	hub := New()
	oldNotices, newNotices := make(chan *sessiontype.Lease, 1), make(chan *sessiontype.Lease, 1)
	addPeer(test, hub, "holder", 0, "", oldNotices)
	lease, err := hub.Acquire(context.Background(), "holder", "room", time.Hour)
	if err != nil {
		test.Fatal(err)
	}
	hub.mu.Lock()
	record := hub.byID[lease.ID]
	hub.mu.Unlock()
	hub.Remove("holder")
	addPeer(test, hub, "holder", 0, "", newNotices)
	hub.notifyExpired(record)
	select {
	case <-newNotices:
		test.Fatal("旧租约不能通知同 ID 新连接")
	default:
	}
}

// TestCapabilityRouting 验证固定优先级胜者、自调用拒绝及失败不改投其他提供者
func TestCapabilityRouting(test *testing.T) {
	hub := New()
	addPeer(test, hub, "caller", 0, "", nil)
	addPeer(test, hub, "low", 10, "echo", nil)
	addPeer(test, hub, "high", 1, "echo", nil)
	request := &capabilitytype.Request{Name: "echo", Format: "text/plain"}
	result, err := hub.Call(context.Background(), "caller", request)
	if err != nil || string(result.GetPayload()) != "high" {
		test.Fatalf("未选择高优先级者：%v %v", result, err)
	}
	if _, err := hub.Call(context.Background(), "high", request); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("不能经路由调用自身：%v", err)
	}
	hub.SetActive("high", false)
	if _, err := hub.Call(context.Background(), "caller", request); status.Code(err) != codes.FailedPrecondition {
		test.Fatalf("禁用不应悄悄改投低优先级者：%v", err)
	}
	hub.Remove("high")
	result, err = hub.Call(context.Background(), "caller", request)
	if err != nil || string(result.GetPayload()) != "low" {
		test.Fatalf("移除连接后应重建映射：%v %v", result, err)
	}
}

// TestHostCapabilityRouting 验证宿主复用优先级索引且不需要插件调用者
func TestHostCapabilityRouting(test *testing.T) {
	hub := New()
	addPeer(test, hub, "low", 10, "render.image.text", nil)
	addPeer(test, hub, "high", 1, "render.image.text", nil)
	request := &capabilitytype.Request{Name: "render.image.text", Format: "application/json", Payload: []byte(`{"text":"help"}`)}

	result, err := hub.CallHost(context.Background(), request)
	if err != nil || string(result.GetPayload()) != "high" {
		test.Fatalf("宿主未选择高优先级提供者：%v %v", result, err)
	}

	hub.SetActive("high", false)
	if _, err := hub.CallHost(context.Background(), request); status.Code(err) != codes.FailedPrecondition {
		test.Fatalf("胜者停用后不应改投低优先级提供者：%v", err)
	}
}
