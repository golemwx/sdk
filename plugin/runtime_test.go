package plugin

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	messageability "github.com/golemwx/sdk/business/message"
	"github.com/golemwx/sdk/topic"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
	eventtype "github.com/golemwx/sdk/types/event"
	messagetype "github.com/golemwx/sdk/types/message"
	plugintype "github.com/golemwx/sdk/types/plugin"
	systemtype "github.com/golemwx/sdk/types/system"
)

// eventFixture 记录独立观察与消费，用于验证所有业务事件共用入口
type eventFixture struct {
	observed int  // 观察调用次数
	consumed int  // 消费调用次数
	handled  bool // 本次处理结果
}

// Metadata 返回事件测试插件的固定声明
func (fixture *eventFixture) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "event-fixture"}
}

// Subscriptions 声明各业务根主题与重叠子主题，验证命中次数不影响投递次数
func (fixture *eventFixture) Subscriptions() []*plugintype.Subscription {
	var subscriptions []*plugintype.Subscription
	for _, name := range []string{topic.MessageAll, topic.MessageText, topic.MessageSystem, topic.SystemAll, topic.ContactAll, topic.ChatroomAll, topic.ChatroomMemberAll} {
		for _, mode := range []plugintype.SubscribeMode{plugintype.SubscribeModeObserver, plugintype.SubscribeModeConsumer} {
			subscriptions = append(subscriptions, &plugintype.Subscription{Topic: name, Mode: mode})
		}
	}
	return subscriptions
}

// OnObserve 记录独立观察回调
func (fixture *eventFixture) OnObserve(ctx context.Context, event *eventtype.Event) {
	fixture.observed++
}

// OnConsume 记录消费回调并返回指定结果
func (fixture *eventFixture) OnConsume(ctx context.Context, event *eventtype.Event) bool {
	fixture.consumed++
	return fixture.handled
}

// TestRuntimeEvents 验证层级订阅去重、非消息事件消费及消费结果不影响观察
func TestRuntimeEvents(test *testing.T) {
	fixture := &eventFixture{}
	runtime, err := newRuntime(fixture)
	if err != nil {
		test.Fatal(err)
	}
	runtime.enabled = true
	events := []*eventtype.Event{
		{Topic: topic.MessageText, Data: &eventtype.Event_Message{Message: &messagetype.Message{Data: &messagetype.Message_Text{Text: &messagetype.Text{Content: "hello"}}}}},
		{Topic: topic.MessagePat, Data: &eventtype.Event_Message{Message: &messagetype.Message{Data: &messagetype.Message_System{System: &messagetype.System{Data: &messagetype.System_Pat{Pat: &messagetype.Pat{From: "alice", To: "bob"}}}}}}},
		{Topic: topic.SystemStart, Data: &eventtype.Event_SystemStart{SystemStart: &systemtype.Start{}}},
		{Topic: topic.SystemStop, Data: &eventtype.Event_SystemStop{SystemStop: &systemtype.Stop{}}},
		{Topic: topic.ContactUpdated, Data: &eventtype.Event_ContactUpdated{ContactUpdated: &contacttype.Updated{}}},
		{Topic: topic.ChatroomMemberJoined, Data: &eventtype.Event_ChatroomMemberJoined{ChatroomMemberJoined: &chatroomtype.MemberJoined{Chatroom: "room"}}},
		{Topic: topic.ChatroomMemberLeft, Data: &eventtype.Event_ChatroomMemberLeft{ChatroomMemberLeft: &chatroomtype.MemberLeft{Chatroom: "room"}}},
		// 入口只检查订阅，不新增主题载荷校验
		{Topic: topic.ContactAdded, Data: &eventtype.Event_SystemStart{SystemStart: &systemtype.Start{}}},
	}
	for _, event := range events {
		test.Run(event.Topic, func(test *testing.T) {
			for _, handled := range []bool{false, true} {
				fixture.handled = handled
				observed, consumed := fixture.observed, fixture.consumed
				if actual, err := runtime.Consume(test.Context(), event); err != nil || actual != handled {
					test.Fatalf("消费结果 %v %v，期望 %v", actual, err, handled)
				}
				if err := runtime.Observe(test.Context(), event); err != nil {
					test.Fatal(err)
				}
				if fixture.observed != observed+1 || fixture.consumed != consumed+1 {
					test.Fatal("重叠订阅应在每种模式只调用一次")
				}
			}
		})
	}
	observed, consumed := fixture.observed, fixture.consumed
	if err := runtime.Observe(test.Context(), &eventtype.Event{Topic: "contact_extra::updated"}); err == nil {
		test.Fatal("插件入口应拒绝未订阅主题")
	}
	if _, err := runtime.Consume(test.Context(), &eventtype.Event{Topic: "contact_extra::updated"}); err == nil {
		test.Fatal("插件入口应拒绝未订阅主题")
	}
	if fixture.observed != observed || fixture.consumed != consumed {
		test.Fatal("未订阅事件不能进入回调")
	}
	if err := runtime.Disable(test.Context()); err != nil {
		test.Fatal(err)
	}
	if _, err := runtime.Consume(test.Context(), events[3]); err == nil {
		test.Fatal("Stop 事件也须在 Disable 之前投递")
	}
}

// runtimeFixture 提供命名配置、业务能力和可控的长回调
type runtimeFixture struct {
	Config  *Config[testSettings]  // 导出的命名配置
	Message messageability.Ability // 消息能力
	mu      sync.Mutex             // 保护测试记录
	log     []string               // 生命周期记录
	period  context.Context        // 最近一次启用周期
	entered chan struct{}          // 消费开始通知
	release chan struct{}          // 控制消费结束
}

// Metadata 返回测试插件固定身份
func (fixture *runtimeFixture) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "runtime-fixture"}
}

// Subscriptions 同时订阅两种模式
func (fixture *runtimeFixture) Subscriptions() []*plugintype.Subscription {
	return []*plugintype.Subscription{{Topic: "message", Mode: plugintype.SubscribeModeObserver}, {Topic: "message", Mode: plugintype.SubscribeModeConsumer}}
}

// record 按顺序记录当前配置下的生命周期
func (fixture *runtimeFixture) record(operation string) {
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	fixture.log = append(fixture.log, operation+":"+fixture.Config.Snapshot.Token)
}

// OnLoad 记录加载
func (fixture *runtimeFixture) OnLoad(ctx context.Context) error { fixture.record("load"); return nil }

// OnUnload 记录资源释放
func (fixture *runtimeFixture) OnUnload(ctx context.Context) error {
	fixture.record("unload")
	return nil
}

// OnEnable 保存启用期上下文
func (fixture *runtimeFixture) OnEnable(ctx context.Context) error {
	fixture.period = ctx
	fixture.record("enable")
	return nil
}

// OnDisable 记录启用期结束
func (fixture *runtimeFixture) OnDisable(ctx context.Context) error {
	fixture.record("disable")
	return nil
}

// OnObserve 独立观察事件
func (fixture *runtimeFixture) OnObserve(ctx context.Context, event *eventtype.Event) {}

// OnConsume 有意忽略取消，用于验证真实排空而不是仅等待网络超时
func (fixture *runtimeFixture) OnConsume(ctx context.Context, event *eventtype.Event) bool {
	if fixture.entered != nil {
		close(fixture.entered)
		<-fixture.release
	}
	return true
}

// Send 提供测试消息能力
func (fixture *runtimeFixture) Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error) {
	return &messagetype.Receipt{ID: 1}, nil
}

// Revoke 提供测试消息撤回能力
func (fixture *runtimeFixture) Revoke(ctx context.Context, receiver string, id int64) error {
	return nil
}

// createRuntime 建立无网络的完整初始运行周期
func createRuntime(test *testing.T) (*runtime, *runtimeFixture) {
	test.Helper()
	config, err := NewConfig(testSettings{Token: "old"})
	if err != nil {
		test.Fatal(err)
	}
	fixture := &runtimeFixture{Config: config}
	runtime, err := newRuntime(fixture)
	if err != nil {
		test.Fatal(err)
	}
	runtime.connect = func(ctx context.Context, id uint32) (bindings, error) {
		return bindings{abilities: map[reflect.Type]any{
			reflect.TypeFor[messageability.Ability](): fixture,
		}}, nil
	}
	ctx := context.Background()
	for _, operation := range []func() error{
		func() error { return runtime.Initialize(ctx, 1) },
		func() error { return runtime.ApplyConfig(ctx, []byte("token='old'")) },
		func() error { return runtime.Load(ctx) },
		func() error { return runtime.Enable(ctx) },
	} {
		if err := operation(); err != nil {
			test.Fatal(err)
		}
	}
	test.Cleanup(func() { _ = runtime.Unload(context.Background()) })
	return runtime, fixture
}

// TestRuntimeReload 验证旧周期排空、两种订阅独立及配置替换顺序
func TestRuntimeReload(test *testing.T) {
	runtime, fixture := createRuntime(test)
	if fixture.Message == nil {
		test.Fatal("命名能力字段未注入")
	}
	fixture.entered, fixture.release = make(chan struct{}), make(chan struct{})
	event := &eventtype.Event{Topic: "message"}
	if err := runtime.Observe(context.Background(), event); err != nil {
		test.Fatal(err)
	}
	consumed := make(chan struct {
		handled bool
		err     error
	}, 1)
	go func() {
		handled, err := runtime.Consume(context.Background(), event)
		consumed <- struct {
			handled bool
			err     error
		}{handled: handled, err: err}
	}()
	<-fixture.entered
	oldPeriod := fixture.period
	applied := make(chan error, 1)
	go func() { applied <- runtime.ApplyConfig(context.Background(), []byte("token='new'")) }()
	<-oldPeriod.Done()
	if fixture.Config.Snapshot.Token != "old" {
		test.Error("在途回调返回前不能更换配置")
	}
	if err := runtime.Observe(context.Background(), event); err == nil {
		test.Error("重载期间不能进入新调用")
	}
	close(fixture.release)
	result := <-consumed
	if result.err != nil || !result.handled {
		test.Fatalf("消费结果无效：%v %v", result.handled, result.err)
	}
	if err := <-applied; err != nil {
		test.Fatal(err)
	}
	want := []string{"load:old", "enable:old", "disable:old", "unload:old", "load:new", "enable:new"}
	if !reflect.DeepEqual(fixture.log, want) {
		test.Fatalf("回调顺序 %v，期望 %v", fixture.log, want)
	}
	if err := runtime.Disable(context.Background()); err != nil {
		test.Fatal(err)
	}
	if err := runtime.ApplyConfig(context.Background(), []byte("token='disabled'")); err != nil {
		test.Fatal(err)
	}
	if err := runtime.Observe(context.Background(), event); err == nil {
		test.Fatal("禁用插件更新配置后不能自动启用")
	}
}

// TestRuntimeLoadRebuildsSnapshot 验证重新加载时恢复正式配置副本
func TestRuntimeLoadRebuildsSnapshot(test *testing.T) {
	runtime, fixture := createRuntime(test)
	fixture.Config.Snapshot.Token = "temporary"
	if err := runtime.Unload(context.Background()); err != nil {
		test.Fatal(err)
	}
	if got := fixture.log[len(fixture.log)-1]; got != "unload:temporary" {
		test.Fatalf("卸载必须仍读取旧副本：%s", got)
	}
	if err := runtime.Load(context.Background()); err != nil {
		test.Fatal(err)
	}
	if fixture.Config.Snapshot.Token != "old" || fixture.log[len(fixture.log)-1] != "load:old" {
		test.Fatalf("新加载周期必须从正式配置重建副本：%+v %v", fixture.Config.Snapshot, fixture.log)
	}
}

// TestRuntimeTimeoutDoesNotDrain 验证超时不能当作回调已经退出
func TestRuntimeTimeoutDoesNotDrain(test *testing.T) {
	runtime, fixture := createRuntime(test)
	fixture.entered, fixture.release = make(chan struct{}), make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = runtime.Consume(context.Background(), &eventtype.Event{Topic: "message"})
	}()
	<-fixture.entered
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := runtime.Unload(ctx); err == nil {
		test.Error("未退出的回调应导致排空超时")
	}
	if len(fixture.log) != 2 {
		test.Errorf("排空失败不能开始释放资源：%v", fixture.log)
	}
	close(fixture.release)
	<-done
	if err := runtime.Unload(context.Background()); err != nil {
		test.Fatal(err)
	}
}
