package frame

import (
	"context"
	"strings"
	"testing"

	commandtype "github.com/golemwx/sdk/types/command"
)

// frameCommandTree 声明供 Frame 宿主执行的命令
type frameCommandTree struct {
	Echo frameEchoCommand `cmd:"" name:"echo" help:"回显内容"` // 回显命令
}

// frameEchoCommand 保存回显命令参数
type frameEchoCommand struct {
	Text string `arg:"" help:"要回显的文本"` // 回显文本
}

// Run 将参数写入由 Frame 绑定的结果对象
func (command *frameEchoCommand) Run(_ context.Context, result *string) error {
	*result = command.Text
	return nil
}

// TestCommandSetRunsAndReturnsParameterHelp 验证 Frame 公开入口复用 SDK 执行和帮助
func TestCommandSetRunsAndReturnsParameterHelp(test *testing.T) {
	set, err := NewCommandSet(&frameCommandTree{})
	if err != nil {
		test.Fatal(err)
	}
	if roots := set.Schema().GetRoots(); len(roots) != 1 || roots[0].GetName() != "echo" {
		test.Fatalf("SDK 命令声明未通过 Frame 入口公开：%v", roots)
	}

	var result string
	if notice, err := set.Run(test.Context(), &commandtype.Invocation{Raw: "/echo hello"}, &frameCommandTree{}, &result); err != nil || notice != "" || result != "hello" {
		test.Fatalf("Frame 命令执行结果 = %q, %q, %v", notice, result, err)
	}

	notice, err := set.Run(test.Context(), &commandtype.Invocation{Raw: "/echo"}, &frameCommandTree{})
	if err != nil || !strings.Contains(notice, "缺少参数 <text>") || !strings.Contains(notice, "用法: /echo <text>") {
		test.Fatalf("Frame 命令入口未返回 SDK 参数帮助：%q, %v", notice, err)
	}
}
