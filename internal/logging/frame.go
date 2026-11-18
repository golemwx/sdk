package logging

import (
	"context"
	"io"
	"log/slog"

	"github.com/hashicorp/go-hclog"
)

// frameSink 接收 go-plugin 已解析的结构化日志，再交给 frame 的 slog
type frameSink struct {
	logger *slog.Logger // frame 当前日志入口
}

// Accept 保留级别和结构化字段，不重复写 stderr
func (sink *frameSink) Accept(name string, level hclog.Level, message string, args ...any) {
	severity := slog.LevelInfo
	switch level {
	case hclog.Trace:
		severity = slogLevelTrace
	case hclog.Debug:
		severity = slog.LevelDebug
	case hclog.Warn:
		severity = slog.LevelWarn
	case hclog.Error:
		severity = slog.LevelError
	}
	fields := make([]any, 0, len(args)+2)
	fields = append(fields, "module", name)
	fields = append(fields, args...)
	sink.logger.Log(context.Background(), severity, message, fields...)
}

// FrameLogger 将进程日志和插件日志统一桥接到 frame 已配置的 slog
func FrameLogger() hclog.Logger {
	logger := hclog.NewInterceptLogger(&hclog.LoggerOptions{Name: "golem-plugin", Level: hclog.Trace, Output: io.Discard})
	logger.RegisterSink(&frameSink{logger: slog.Default()})
	return logger
}
