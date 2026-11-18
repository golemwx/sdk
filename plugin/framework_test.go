package plugin

import (
	"context"
	"testing"

	capabilitytype "github.com/golemwx/sdk/types/capability"
	sessiontype "github.com/golemwx/sdk/types/session"
)

// frameworkFixture 用同一启用周期验证两种新回调的排空行为
type frameworkFixture struct {
	basicPlugin                 // 固定元数据
	entered     chan struct{}   // 当前回调进入通知
	release     chan struct{}   // 当前回调退出许可
	period      context.Context // 启用期取消信号
	stopped     chan struct{}   // 禁用回调执行通知
}

// Capabilities 声明测试能力
func (fixture *frameworkFixture) Capabilities() []*capabilitytype.Spec {
	return []*capabilitytype.Spec{{Name: "test"}}
}

// OnCapability 有意忽略取消以验证排空等待实际返回
func (fixture *frameworkFixture) OnCapability(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	close(fixture.entered)
	<-fixture.release
	return &capabilitytype.Result{Format: "text/plain"}, nil
}

// OnLeaseExpired 同样属于实际在途业务回调
func (fixture *frameworkFixture) OnLeaseExpired(ctx context.Context, lease *sessiontype.Lease) error {
	close(fixture.entered)
	<-fixture.release
	return nil
}

// OnEnable 暴露启用周期取消通知供测试排序
func (fixture *frameworkFixture) OnEnable(ctx context.Context) error {
	fixture.period = ctx
	return nil
}

// OnDisable 标记排空已完成
func (fixture *frameworkFixture) OnDisable(ctx context.Context) error {
	close(fixture.stopped)
	return nil
}

// TestFrameworkCallbackDrain 验证能力调用和到期通知都在禁用前真实排空
func TestFrameworkCallbackDrain(test *testing.T) {
	for _, mode := range []string{"capability", "lease"} {
		test.Run(mode, func(test *testing.T) {
			fixture := &frameworkFixture{entered: make(chan struct{}), release: make(chan struct{}), stopped: make(chan struct{})}
			runtime, err := newRuntime(fixture)
			if err != nil {
				test.Fatal(err)
			}
			runtime.connect = func(ctx context.Context, id uint32) (bindings, error) { return bindings{}, nil }
			ctx := context.Background()
			for _, operation := range []func() error{func() error { return runtime.Initialize(ctx, 1) }, func() error { return runtime.Load(ctx) }, func() error { return runtime.Enable(ctx) }} {
				if err := operation(); err != nil {
					test.Fatal(err)
				}
			}
			descriptor, err := runtime.Describe(ctx)
			if err != nil || len(descriptor.Capabilities) != 1 || !descriptor.LeaseExpirationHandler {
				test.Fatalf("新声明未进入 Describe：%v %v", descriptor, err)
			}
			completed := make(chan error, 1)
			go func() {
				if mode == "capability" {
					_, err := runtime.Capability(ctx, &capabilitytype.Request{Name: "test", Format: "text/plain"})
					completed <- err
				} else {
					completed <- runtime.LeaseExpired(ctx, &sessiontype.Lease{ID: "id", Target: "room"})
				}
			}()
			<-fixture.entered
			disabled := make(chan error, 1)
			go func() { disabled <- runtime.Disable(ctx) }()
			<-fixture.period.Done()
			select {
			case <-fixture.stopped:
				test.Error("不能在真实回调退出前禁用资源")
			default:
			}
			close(fixture.release)
			if err := <-completed; err != nil {
				test.Fatal(err)
			}
			if err := <-disabled; err != nil {
				test.Fatal(err)
			}
			<-fixture.stopped
		})
	}
}

// TestFrameworkDeclarations 验证提供能力名称重复时在启动阶段失败
func TestFrameworkDeclarations(test *testing.T) {
	fixture := &invalidCapabilityFixture{}
	if _, err := newRuntime(fixture); err == nil {
		test.Fatal("能力名重复不能进入 frame 路由")
	}
}

// invalidCapabilityFixture 声明非法重复能力
type invalidCapabilityFixture struct{ frameworkFixture }

// Capabilities 返回重复名称
func (fixture *invalidCapabilityFixture) Capabilities() []*capabilitytype.Spec {
	return []*capabilitytype.Spec{{Name: "same"}, {Name: "same"}}
}
