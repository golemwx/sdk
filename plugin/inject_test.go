package plugin

import (
	"context"
	"reflect"
	"testing"

	messageability "github.com/golemwx/sdk/business/message"
	plugintype "github.com/golemwx/sdk/types/plugin"
)

// basicPlugin 提供无配置的最小插件
type basicPlugin struct{}

// Metadata 返回测试标识
func (instance *basicPlugin) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "basic"}
}

// embeddedFixture 同时使用匿名配置与匿名能力
type embeddedFixture struct {
	basicPlugin            // 元数据实现
	*Config[testSettings]  // 匿名配置
	messageability.Ability // 匿名消息能力
}

// hiddenConfigFixture 声明不允许的未导出配置字段
type hiddenConfigFixture struct {
	basicPlugin                       // 元数据实现
	config      *Config[testSettings] // 未导出配置
}

// duplicateConfigFixture 声明不允许的两个配置句柄
type duplicateConfigFixture struct {
	basicPlugin                       // 元数据实现
	First       *Config[testSettings] // 第一个配置
	Second      *Config[testSettings] // 第二个配置
}

// halfLifecycle 缺少卸载回调
type halfLifecycle struct{ basicPlugin }

// OnLoad 只实现一侧，用于验证启动错误
func (instance *halfLifecycle) OnLoad(ctx context.Context) error { return nil }

// TestDiscoveryForms 验证两类配置字段、异常声明与无配置流程
func TestDiscoveryForms(test *testing.T) {
	config, err := NewConfig(testSettings{Token: "valid"})
	if err != nil {
		test.Fatal(err)
	}
	embedded := &embeddedFixture{Config: config}
	runtime, err := newRuntime(embedded)
	if err != nil {
		test.Fatal(err)
	}
	runtime.connect = func(ctx context.Context, id uint32) (bindings, error) {
		return bindings{abilities: map[reflect.Type]any{
			reflect.TypeFor[messageability.Ability](): &runtimeFixture{},
		}}, nil
	}
	if err := runtime.Initialize(context.Background(), 1); err != nil || embedded.Ability == nil {
		test.Fatalf("匿名能力未注入：%v", err)
	}
	if err := runtime.ApplyConfig(context.Background(), []byte("token='new'")); err != nil || embedded.Snapshot.Token != "new" {
		test.Fatalf("匿名配置未安装：%v", err)
	}
	for _, scenario := range []struct {
		name     string // 用例名称
		instance Plugin // 非法声明
	}{
		{name: "nil config", instance: &embeddedFixture{}},
		{name: "zero config", instance: &embeddedFixture{Config: &Config[testSettings]{}}},
		{name: "hidden config", instance: &hiddenConfigFixture{config: config}},
		{name: "duplicate config", instance: &duplicateConfigFixture{First: config, Second: config}},
		{name: "half lifecycle", instance: &halfLifecycle{}},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			if _, err := newRuntime(scenario.instance); err == nil {
				test.Fatal("非法声明应在启动阶段拒绝")
			}
		})
	}
	minimal, err := newRuntime(&basicPlugin{})
	if err != nil {
		test.Fatal(err)
	}
	minimal.connect = func(ctx context.Context, id uint32) (bindings, error) { return bindings{}, nil }
	for _, operation := range []func() error{
		func() error { return minimal.Initialize(context.Background(), 1) },
		func() error { return minimal.Load(context.Background()) },
		func() error { return minimal.Enable(context.Background()) },
		func() error { return minimal.Unload(context.Background()) },
	} {
		if err := operation(); err != nil {
			test.Fatal(err)
		}
	}
	if err := minimal.ApplyConfig(context.Background(), nil); err == nil {
		test.Fatal("无配置插件不能接收配置")
	}
	empty, err := NewConfig(struct{}{})
	if err != nil || empty.defaultTOML() == nil {
		test.Fatalf("空结构体模板仍是已构造句柄：%v", err)
	}
}

// repeatedAbilityFixture 声明同一能力的两个独立命名字段
type repeatedAbilityFixture struct {
	basicPlugin                        // 元数据实现
	First       messageability.Ability // 第一处消息能力
	Second      messageability.Ability // 第二处消息能力
}

// similarAbility 刻意保留相同方法集合以验证类型准确匹配
type similarAbility interface {
	messageability.Ability
}

// TestAbilityBindings 验证固定映射的类型边界以及同连接重复字段注入
func TestAbilityBindings(test *testing.T) {
	if !isAbility(reflect.TypeFor[messageability.Ability]()) || isAbility(reflect.TypeFor[similarAbility]()) {
		test.Fatal("能力识别必须按准确接口类型，而不是仅比较方法集合")
	}
	fixture := &repeatedAbilityFixture{}
	implementation := &runtimeFixture{}
	if err := inject(fixture, bindings{abilities: map[reflect.Type]any{
		reflect.TypeFor[messageability.Ability](): implementation,
	}}); err != nil {
		test.Fatal(err)
	}
	if fixture.First != implementation || fixture.Second != implementation {
		test.Fatal("重复声明字段必须引用同一连接的能力实现")
	}
	var missing *runtimeFixture
	if err := inject(fixture, bindings{abilities: map[reflect.Type]any{
		reflect.TypeFor[messageability.Ability](): missing,
	}}); err == nil {
		test.Fatal("类型存在但值为 nil 的能力必须被拒绝")
	}
}
