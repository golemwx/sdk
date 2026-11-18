package plugin

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

// testSettings 覆盖标量、集合和可变指针
type testSettings struct {
	Token  string            `toml:"token" validate:"required"` // 必填项
	Count  int               `toml:"count" validate:"gte=0"`    // 数量
	Names  []string          `toml:"names"`                     // 名称列表
	Labels map[string]string `toml:"labels"`                    // 标签
	Nested *testNested       `toml:"nested"`                    // 嵌套值
}

// testNested 用于验证嵌套指针隔离
type testNested struct {
	Value string `toml:"value"` // 测试值
}

// EmbeddedTestSettings 为配置匿名嵌入字段
type EmbeddedTestSettings struct {
	Labels map[string]string `toml:"labels"` // 标签
}

// embeddedConfigSettings 提供匿名嵌入的配置结构
type embeddedConfigSettings struct {
	EmbeddedTestSettings // 嵌入配置
}

// installConfig 在测试中执行首次安装，不运行资源生命周期
func installConfig[T any](test *testing.T, config *Config[T], data []byte) {
	test.Helper()
	publish, _, err := config.prepare(data)
	if err != nil {
		test.Fatal(err)
	}
	publish()
	config.finish()
}

// TestConfigValidation 验证不完整模板、严格校验与副本隔离
func TestConfigValidation(test *testing.T) {
	defaults := testSettings{Names: []string{"old"}, Labels: map[string]string{"default": "old"}, Nested: &testNested{Value: "old"}}
	config, err := NewConfig(defaults)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := config.check(config.defaultTOML()); err == nil {
		test.Fatal("首次安装必须检查必填值")
	}
	data := []byte("token = 'valid'\ncount = 2\n")
	installConfig(test, config, data)
	config.Snapshot.Names[0] = "changed"
	config.Snapshot.Labels["default"] = "changed"
	config.Snapshot.Nested.Value = "changed"
	defaults.Nested.Value = "outside"
	if changed, err := config.check(data); err != nil || changed {
		test.Fatalf("工作副本不能修改正式值：%v %v", changed, err)
	}
	for _, scenario := range []struct {
		name string // 用例名称
		data string // 输入配置
	}{
		{name: "unknown field", data: "token='valid'\nunknown='secret-value'"},
		{name: "invalid type", data: "token=123"},
		{name: "invalid range", data: "token='valid'\ncount=-1"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			_, err := config.check([]byte(scenario.data))
			if err == nil || strings.Contains(err.Error(), "secret-value") {
				test.Fatalf("应返回不包含配置值的错误：%v", err)
			}
		})
	}
}

// TestConfigCollectionReplacement 验证匿名嵌入和大小写变体也能清空默认集合
func TestConfigCollectionReplacement(test *testing.T) {
	for _, scenario := range []struct {
		name     string                 // 用例名称
		defaults embeddedConfigSettings // 默认值
		data     []byte                 // 输入配置
	}{
		{name: "anonymous field", defaults: embeddedConfigSettings{EmbeddedTestSettings: EmbeddedTestSettings{Labels: map[string]string{"default": "old"}}}, data: []byte("[labels]\n")},
		{name: "case insensitive field", defaults: embeddedConfigSettings{EmbeddedTestSettings: EmbeddedTestSettings{Labels: map[string]string{"default": "old"}}}, data: []byte("[LABELS]\n")},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			config, err := NewConfig(scenario.defaults)
			if err != nil {
				test.Fatal(err)
			}
			candidate, _, err := config.decode(scenario.data)
			if err != nil {
				test.Fatal(err)
			}
			if len(candidate.Labels) != 0 {
				test.Fatalf("显式空集合应清除默认项：%v", candidate.Labels)
			}
		})
	}
}

// TestConfigUpdate 验证正式值来源、集合删除和重入保护
func TestConfigUpdate(test *testing.T) {
	config, err := NewConfig(testSettings{Token: "default", Labels: map[string]string{"remove": "value"}})
	if err != nil {
		test.Fatal(err)
	}
	installConfig(test, config, config.defaultTOML())
	config.Snapshot.Token = "temporary"
	var saved []byte
	config.bind(func(ctx context.Context, data []byte) error { saved = bytes.Clone(data); return nil })
	if err := config.Update(context.Background(), func(candidate *testSettings) error {
		if candidate.Token != "default" {
			test.Fatal("Update 必须从正式值开始")
		}
		delete(candidate.Labels, "remove")
		candidate.Token = "saved"
		return nil
	}); err != nil {
		test.Fatal(err)
	}
	if config.Snapshot.Token != "temporary" {
		test.Fatal("保存响应不能提前替换副本")
	}
	if err := config.Update(context.Background(), func(candidate *testSettings) error { return nil }); err == nil {
		test.Fatal("应用前应拒绝后续 Update")
	}
	installConfig(test, config, saved)
	if config.Snapshot.Token != "saved" || len(config.Snapshot.Labels) != 0 {
		test.Fatalf("集合应整体替换：%+v", config.Snapshot)
	}
	expected := errors.New("save failed")
	config.bind(func(ctx context.Context, data []byte) error { return expected })
	if err := config.Update(context.Background(), func(candidate *testSettings) error { candidate.Count++; return nil }); !errors.Is(err, expected) {
		test.Fatalf("保存错误必须保留：%v", err)
	}
	if config.busy || config.Snapshot.Count != 0 {
		test.Fatal("保存失败应释放占位并保留旧值")
	}
}

// TestConfigConcurrentUpdate 验证保存前就占用更新入口
func TestConfigConcurrentUpdate(test *testing.T) {
	config, err := NewConfig(testSettings{Token: "valid"})
	if err != nil {
		test.Fatal(err)
	}
	installConfig(test, config, config.defaultTOML())
	entered, release := make(chan struct{}), make(chan struct{})
	config.bind(func(ctx context.Context, data []byte) error {
		close(entered)
		<-release
		return errors.New("save failed")
	})
	done := make(chan error, 1)
	go func() {
		done <- config.Update(context.Background(), func(candidate *testSettings) error { candidate.Count++; return nil })
	}()
	<-entered
	if err := config.Update(context.Background(), func(candidate *testSettings) error { test.Error("第二次修改不应执行"); return nil }); err == nil {
		test.Error("保存期间必须拒绝第二次更新")
	}
	close(release)
	if err := <-done; err == nil {
		test.Fatal("预期保存失败")
	}
}

// TestConfigOmittedValue 验证省略指针导致默认值重新出现时拒绝持久化
func TestConfigOmittedValue(test *testing.T) {
	config, err := NewConfig(testSettings{Token: "valid", Nested: &testNested{Value: "default"}})
	if err != nil {
		test.Fatal(err)
	}
	installConfig(test, config, config.defaultTOML())
	saved := false
	config.bind(func(ctx context.Context, data []byte) error { saved = true; return nil })
	err = config.Update(context.Background(), func(candidate *testSettings) error { candidate.Nested = nil; return nil })
	if err == nil || saved || config.busy || config.Snapshot.Nested.Value != "default" {
		test.Fatalf("无法持久化的省略值应在保存前被拒绝：%v", err)
	}
	if err := config.Update(context.Background(), func(candidate *testSettings) error { return nil }); err != nil {
		test.Fatalf("失败后必须能继续提交配置：%v", err)
	}
}
