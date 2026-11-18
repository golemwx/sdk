package plugin

import (
	"bytes"
	"context"
	"reflect"
	"sync"

	"github.com/golemwx/sdk/internal/fault"
	"github.com/golemwx/sdk/internal/validate"
	toml "github.com/pelletier/go-toml/v2"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Config 保存正式配置与当前加载周期的独立工作副本
//
// Snapshot 的修改不持久化，并发修改由插件自行同步
// 仅 Update 可以提交配置，重载时 SDK 会重建 Snapshot
type Config[T any] struct {
	Snapshot T // 当前加载周期的独立配置副本

	mu       sync.Mutex                          // 保护配置更新状态
	defaults []byte                              // 固定默认模板
	current  []byte                              // 正式配置的规范 TOML
	pending  []byte                              // 至多一个待应用候选
	busy     bool                                // 更新占位
	ready    bool                                // 是否安装正式配置
	created  bool                                // 是否通过构造函数初始化
	save     func(context.Context, []byte) error // frame 保存入口
}

// configHandle 连接泛型配置和非泛型运行时
type configHandle interface {
	defaultTOML() []byte
	bind(func(context.Context, []byte) error)
	check([]byte) (bool, error)
	prepare([]byte) (func(), bool, error)
	refreshSnapshot() error
	finish()
	abandon([]byte) error
}

// NewConfig 构造配置句柄，允许默认模板尚未满足业务必填规则
func NewConfig[T any](defaults T) (*Config[T], error) {
	if reflect.TypeFor[T]().Kind() != reflect.Struct {
		return nil, status.Error(codes.InvalidArgument, "配置类型必须是结构体")
	}
	if err := checkConfigType(reflect.TypeFor[T](), make(map[reflect.Type]bool)); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	data, err := toml.Marshal(defaults)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "默认配置无法编码")
	}
	var snapshot T
	if err := decodeConfigValue(data, &snapshot); err != nil {
		return nil, status.Error(codes.InvalidArgument, "默认配置无法解码")
	}
	return &Config[T]{Snapshot: snapshot, defaults: bytes.Clone(data), created: true}, nil
}

// defaultTOML 返回独立的默认配置模板
func (config *Config[T]) defaultTOML() []byte {
	if !config.created {
		return nil
	}
	if len(config.defaults) == 0 {
		return []byte{}
	}
	return bytes.Clone(config.defaults)
}

// bind 在初始化阶段绑定保存通道
func (config *Config[T]) bind(save func(context.Context, []byte) error) {
	config.mu.Lock()
	defer config.mu.Unlock()
	config.save = save
}

// decode 在默认值基础上严格解码并生成规范内容
func (config *Config[T]) decode(data []byte) (T, []byte, error) {
	var candidate T
	if err := decodeConfigValue(config.defaults, &candidate); err != nil {
		return candidate, nil, status.Error(codes.Internal, "默认模板无效")
	}
	if err := decodeConfigValue(data, &candidate); err != nil {
		return candidate, nil, status.Error(codes.InvalidArgument, "配置字段或格式无效："+configDecodeReason(err))
	}
	canonical, err := toml.Marshal(candidate)
	if err != nil {
		return candidate, nil, status.Error(codes.InvalidArgument, "配置无法编码")
	}
	return candidate, canonical, nil
}

// validateConfig 执行字段校验及配置类型的业务校验
func validateConfig[T any](candidate *T) error {
	return fault.Protect("config.validate", func() error {
		if err := validate.Validate(candidate); err != nil {
			return status.Error(codes.InvalidArgument, err.Error())
		}
		if validator, ok := any(candidate).(interface{ Validate() error }); ok {
			if err := validator.Validate(); err != nil {
				return status.Error(codes.InvalidArgument, err.Error())
			}
		}
		return nil
	})
}

// check 检查候选配置，不发布任何配置或副本
func (config *Config[T]) check(data []byte) (bool, error) {
	candidate, canonical, err := config.decode(data)
	if err != nil {
		return false, err
	}
	config.mu.Lock()
	same := config.ready && bytes.Equal(config.current, canonical)
	config.mu.Unlock()
	if same {
		return false, nil
	}
	return true, validateConfig(&candidate)
}

// prepare 校验并占用应用入口，返回仅在排空后调用的发布函数
func (config *Config[T]) prepare(data []byte) (func(), bool, error) {
	candidate, canonical, err := config.decode(data)
	if err != nil {
		return nil, false, err
	}
	if err := validateConfig(&candidate); err != nil {
		return nil, false, err
	}
	var snapshot T
	if err := decodeConfigValue(canonical, &snapshot); err != nil {
		return nil, false, status.Error(codes.Internal, "配置副本无法创建")
	}
	config.mu.Lock()
	defer config.mu.Unlock()
	if config.busy && !bytes.Equal(config.pending, canonical) {
		return nil, false, status.Error(codes.FailedPrecondition, "配置正在更新")
	}
	changed := !config.ready || !bytes.Equal(config.current, canonical)
	config.busy = true
	config.pending = bytes.Clone(canonical)
	return func() {
		config.mu.Lock()
		defer config.mu.Unlock()
		config.current = bytes.Clone(canonical)
		config.ready = true
		config.Snapshot = snapshot
	}, changed, nil
}

// refreshSnapshot 从正式配置为新加载周期创建独立副本
func (config *Config[T]) refreshSnapshot() error {
	config.mu.Lock()
	if !config.ready {
		config.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "正式配置尚未安装")
	}
	current := bytes.Clone(config.current)
	config.mu.Unlock()

	var snapshot T
	if err := decodeConfigValue(current, &snapshot); err != nil {
		return status.Error(codes.Internal, "正式配置副本无法创建")
	}
	config.Snapshot = snapshot
	return nil
}

// finish 释放当前更新占位
func (config *Config[T]) finish() {
	config.mu.Lock()
	defer config.mu.Unlock()
	config.busy = false
	config.pending = nil
}

// abandon 只释放匹配的候选占位，不回滚文件或正式配置
func (config *Config[T]) abandon(data []byte) error {
	_, canonical, err := config.decode(data)
	if err != nil {
		return err
	}
	config.mu.Lock()
	defer config.mu.Unlock()
	if config.busy && !bytes.Equal(config.pending, canonical) {
		return status.Error(codes.FailedPrecondition, "待应用候选不匹配")
	}
	config.busy = false
	config.pending = nil
	return nil
}

// Update 在正式配置的独立候选上修改并保存，应用由 frame 异步安排
//
// 返回成功表示已保存并受理应用；当前回调仍使用旧 Snapshot
// mutate 不得保留候选指针或递归调用 Update
func (config *Config[T]) Update(ctx context.Context, mutate func(*T) error) error {
	if err := fault.Context(ctx, "config.update"); err != nil {
		return err
	}
	if config == nil || mutate == nil {
		return status.Error(codes.InvalidArgument, "配置句柄和修改回调不能为空")
	}
	config.mu.Lock()
	if config.busy || !config.ready || config.save == nil {
		config.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "配置尚未就绪或正在更新")
	}
	config.busy = true
	current, save := bytes.Clone(config.current), config.save
	config.mu.Unlock()
	accepted := false
	defer func() {
		if !accepted {
			config.finish()
		}
	}()
	var candidate T
	if err := decodeConfigValue(current, &candidate); err != nil {
		return status.Error(codes.Internal, "正式配置无法读取")
	}
	if err := fault.Protect("config.update", func() error { return mutate(&candidate) }); err != nil {
		return err
	}
	if err := validateConfig(&candidate); err != nil {
		return err
	}
	data, err := toml.Marshal(candidate)
	if err != nil {
		return status.Error(codes.InvalidArgument, "候选配置无法编码")
	}
	_, normalized, err := config.decode(data)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, normalized) {
		return status.Error(codes.InvalidArgument, "候选配置包含无法持久化的省略值，请显式设置默认值或空集合")
	}
	if bytes.Equal(current, data) {
		return nil
	}
	config.mu.Lock()
	config.pending = bytes.Clone(data)
	config.mu.Unlock()
	if err := save(ctx, bytes.Clone(data)); err != nil {
		return err
	}
	accepted = true
	return nil
}
