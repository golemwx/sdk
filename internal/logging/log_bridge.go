// Package logging 连接插件 slog 日志与 go-plugin 日志通道
package logging

import (
	"context"
	"log/slog"
	"os"
	"strings"

	hclog "github.com/hashicorp/go-hclog"
)

const (
	slogLevelTrace = slog.LevelDebug - 4 // slog 中对应 hclog Trace 的级别
)

// logIdentity 是插件进程与宿主共用的可信身份来源
type logIdentity struct {
	id   string // 插件固定标识
	name string // 插件展示名称
}

// identityHandler 在最终输出前移除不可信字段并注入宿主确认的插件身份
//
// 无论插件使用 With、WithGroup 还是记录级 Attr，同名保留字段都会被移除；
// 因而插件无法覆盖宿主最终看到的 plugin_id/plugin_name
type identityHandler struct {
	next     slog.Handler // 下一级输出处理器
	identity *logIdentity // 可信身份来源
}

// Enabled 沿用底层输出级别
func (h *identityHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Handle 清理保留字段并附加可信身份
func (h *identityHandler) Handle(ctx context.Context, record slog.Record) error {
	filtered := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		if clean, ok := sanitizeLogAttr(attr); ok {
			filtered.AddAttrs(clean)
		}
		return true
	})
	if h.identity != nil {
		if h.identity.id != "" {
			filtered.AddAttrs(slog.String("plugin_id", h.identity.id))
		}
		if h.identity.name != "" {
			filtered.AddAttrs(slog.String("plugin_name", h.identity.name))
		}
	}
	return h.next.Handle(ctx, filtered)
}

// WithAttrs 在派生 logger 时过滤不可信身份字段
func (h *identityHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		if value, ok := sanitizeLogAttr(attr); ok {
			clean = append(clean, value)
		}
	}
	return &identityHandler{next: h.next.WithAttrs(clean), identity: h.identity}
}

// WithGroup 派生日志分组并继续共享固定身份
func (h *identityHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &identityHandler{next: h.next.WithGroup(name), identity: h.identity}
}

// sanitizeLogAttr 递归删除空字段和保留字段
func sanitizeLogAttr(attr slog.Attr) (slog.Attr, bool) {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return slog.Attr{}, false
	}
	if isReservedLogKey(attr.Key) {
		return slog.Attr{}, false
	}
	if attr.Value.Kind() != slog.KindGroup {
		if attr.Key == "" {
			return slog.Attr{}, false
		}
		return attr, true
	}
	group := attr.Value.Group()
	if len(group) == 0 {
		return slog.Attr{}, false
	}
	clean := make([]slog.Attr, 0, len(group))
	for _, child := range group {
		if value, ok := sanitizeLogAttr(child); ok {
			clean = append(clean, value)
		}
	}
	if len(clean) == 0 {
		return slog.Attr{}, false
	}
	return slog.Attr{Key: attr.Key, Value: slog.GroupValue(clean...)}, true
}

// hclogSlogHandler 将 slog 记录转换成 hclog 的扁平静态字段
//
// go-plugin 只把 stderr 上的 hclog JSON 当作结构化日志通道。group 使用
// 点分前缀表示，既保留字段命名空间，也不需要私有日志 RPC
type hclogSlogHandler struct {
	logger hclog.Logger // go-plugin 结构化日志入口
	prefix string       // 当前分组的点分前缀
}

// Enabled 按 hclog 的实际配置过滤级别
func (h *hclogSlogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return hclogLevelEnabled(h.logger, hclogLevelFromSlog(level))
}

// Handle 将单条 slog 记录写入 go-plugin 日志通道
func (h *hclogSlogHandler) Handle(_ context.Context, record slog.Record) error {
	args := make([]any, 0, record.NumAttrs()*2)
	record.Attrs(func(attr slog.Attr) bool {
		args = appendSlogAttr(args, h.prefix, attr)
		return true
	})
	h.logger.Log(hclogLevelFromSlog(record.Level), record.Message, args...)
	return nil
}

// WithAttrs 保留派生 logger 的固定属性
func (h *hclogSlogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	args := make([]any, 0, len(attrs)*2)
	for _, attr := range attrs {
		args = appendSlogAttr(args, h.prefix, attr)
	}
	if len(args) == 0 {
		return h
	}
	return &hclogSlogHandler{logger: h.logger.With(args...), prefix: h.prefix}
}

// WithGroup 将新分组追加到扁平字段前缀
func (h *hclogSlogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return &hclogSlogHandler{logger: h.logger, prefix: h.prefix + name + "."}
}

// appendSlogAttr 将分组属性展开成 hclog 的键值参数
func appendSlogAttr(args []any, prefix string, attr slog.Attr) []any {
	attr.Value = attr.Value.Resolve()
	if attr.Equal(slog.Attr{}) {
		return args
	}
	if attr.Value.Kind() == slog.KindGroup {
		group := attr.Value.Group()
		if len(group) == 0 {
			return args
		}
		nextPrefix := prefix
		if attr.Key != "" {
			nextPrefix += attr.Key + "."
		}
		for _, child := range group {
			args = appendSlogAttr(args, nextPrefix, child)
		}
		return args
	}
	if attr.Key == "" {
		return args
	}
	key := prefix + attr.Key
	if isReservedLogKey(attr.Key) {
		key = attr.Key
	}
	return append(args, key, attr.Value.Any())
}

// hclogLevelFromSlog 映射两个日志接口的级别
func hclogLevelFromSlog(level slog.Level) hclog.Level {
	switch {
	case level < slog.LevelDebug:
		return hclog.Trace
	case level < slog.LevelInfo:
		return hclog.Debug
	case level < slog.LevelWarn:
		return hclog.Info
	case level < slog.LevelError:
		return hclog.Warn
	default:
		return hclog.Error
	}
}

// hclogLevelEnabled 检查对应级别是否会输出
func hclogLevelEnabled(logger hclog.Logger, level hclog.Level) bool {
	switch level {
	case hclog.Trace:
		return logger.IsTrace()
	case hclog.Debug:
		return logger.IsDebug()
	case hclog.Info:
		return logger.IsInfo()
	case hclog.Warn:
		return logger.IsWarn()
	case hclog.Error:
		return logger.IsError()
	default:
		return false
	}
}

// isReservedLogKey 保护身份与日志通道的固定字段
func isReservedLogKey(key string) bool {
	switch key {
	case "plugin_id", "plugin_name", "timestamp", "@timestamp", "@module", "@message", "@level":
		return true
	default:
		return false
	}
}

var _ slog.Handler = (*identityHandler)(nil)
var _ slog.Handler = (*hclogSlogHandler)(nil)

// Setup 绑定进程日志身份并返回 go-plugin 使用的日志入口
func Setup(id, name string) hclog.Logger {
	identity := &logIdentity{id: strings.TrimSpace(id), name: strings.TrimSpace(name)}
	logger := hclog.New(&hclog.LoggerOptions{
		Level:      hclog.Debug,
		Output:     os.Stderr,
		JSONFormat: true,
	})
	slog.SetDefault(slog.New(&identityHandler{
		next:     &hclogSlogHandler{logger: logger},
		identity: identity,
	}))
	return logger
}
