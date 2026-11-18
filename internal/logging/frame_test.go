package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// TestFrameLogBridge 验证 go-plugin 级别及结构化属性进入 frame 已有日志系统
func TestFrameLogBridge(test *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)
	logger := FrameLogger().Named("fixture").With("plugin_id", "id")
	logger.Warn("插件日志", "count", 2)
	text := output.String()
	for _, value := range []string{`"level":"WARN"`, `"msg":"插件日志"`, `"plugin_id":"id"`, `"count":2`} {
		if !strings.Contains(text, value) {
			test.Fatalf("桥接丢失 %s：%s", value, text)
		}
	}
	if strings.Count(text, "插件日志") != 1 {
		test.Fatalf("日志被重复输出：%s", text)
	}
}
