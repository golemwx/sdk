package frame

import (
	"context"

	commandset "github.com/golemwx/sdk/internal/command"
	commandtype "github.com/golemwx/sdk/types/command"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// CommandSet 是供 Frame 宿主复用的 SDK 命令声明、帮助和执行入口
type CommandSet struct {
	set *commandset.Set // SDK 统一解析器
}

// NewCommandSet 按 SDK 插件命令约定构造可供 Frame 执行的命令集
func NewCommandSet(declaration any) (*CommandSet, error) {
	set, err := commandset.NewSet(declaration)
	if err != nil {
		return nil, err
	}
	return &CommandSet{set: set}, nil
}

// Schema 返回命令声明副本
func (set *CommandSet) Schema() *commandtype.Spec {
	if set == nil || set.set == nil {
		return nil
	}
	return set.set.Schema()
}

// Run 使用 SDK 统一解析器执行命令，并绑定宿主为本地命令提供的额外依赖
func (set *CommandSet) Run(ctx context.Context, invocation *commandtype.Invocation, instance any, bindings ...any) (string, error) {
	if set == nil || set.set == nil {
		return "", status.Error(codes.FailedPrecondition, "SDK 命令集尚未初始化")
	}
	return set.set.Run(ctx, invocation, instance, bindings...)
}
