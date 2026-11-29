package command

import (
	"context"
	"strings"
	"sync"
	"testing"

	commandtype "github.com/golemwx/sdk/types/command"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// commandRoot 声明普通与管理员命令
type commandRoot struct {
	Echo   echoCommand `cmd:"" name:"echo" aliases:"say" help:"回显"` // 普通命令
	Secret echoCommand `cmd:"" name:"secret" scope:"owner"`         // 管理员命令
}

// parentCommandRoot 声明带子命令的父命令
type parentCommandRoot struct {
	Parent struct {
		Echo echoCommand `cmd:"" name:"echo" help:"回显"` // 需要文本的叶子命令
	} `cmd:"" name:"parent" help:"父命令"` // 父命令
}

// exampleCommandRoot 声明与示例插件一致的 /example call 命令
type exampleCommandRoot struct {
	Example struct {
		Call echoCommand `cmd:"" name:"call" help:"调用能力"` // 需要文本的子命令
	} `cmd:"" name:"example" help:"示例插件命令"` // 命令前缀
}

// echoCommand 保存一次命令的参数
type echoCommand struct {
	Text string `arg:"" help:"文本"` // 文本
}

// businessFailureCommand 声明用于确认业务错误仍按错误返回的命令
type businessFailureCommand struct{}

// Run 模拟参数解析完成后的业务失败
func (*businessFailureCommand) Run(context.Context) error {
	return status.Error(codes.InvalidArgument, "业务参数被拒绝")
}

// commandSink 接收并发执行结果
type commandSink struct {
	results chan string // 调用结果
}

// Run 将本次参数交给显式绑定的业务对象
func (command *echoCommand) Run(ctx context.Context, sink *commandSink) error {
	sink.results <- command.Text
	return nil
}

// TestSetExecution 验证参数绑定、帮助、身份范围及并发参数隔离
func TestSetExecution(test *testing.T) {
	set, err := NewSet(&commandRoot{})
	if err != nil {
		test.Fatal(err)
	}
	if len(set.Schema().Roots) != 2 || set.Schema().Roots[1].Scope != commandtype.ScopeOwner {
		test.Fatal("命令描述与执行范围不匹配")
	}
	sink := &commandSink{results: make(chan string, 2)}
	var group sync.WaitGroup
	for _, text := range []string{"first value", "second value"} {
		group.Go(func() {
			_, err := set.Run(context.Background(), &commandtype.Invocation{Raw: "/say '" + text + "'"}, sink)
			if err != nil {
				test.Error(err)
			}
		})
	}
	group.Wait()
	close(sink.results)
	seen := make(map[string]bool)
	for result := range sink.results {
		seen[result] = true
	}
	if !seen["first value"] || !seen["second value"] {
		test.Fatalf("并发参数相互覆盖：%v", seen)
	}
	_, err = set.Run(context.Background(), &commandtype.Invocation{Raw: "/secret value"}, sink)
	if status.Code(err) != codes.PermissionDenied {
		test.Fatalf("管理员范围检查失败：%v", err)
	}
	help, err := set.Run(context.Background(), &commandtype.Invocation{Raw: "/echo --help"}, sink)
	if err != nil || !strings.Contains(help, "echo") {
		test.Fatalf("帮助未通过返回值输出：%q %v", help, err)
	}
}

// TestSetParentWithoutChildReturnsHelp 验证只输入父命令时返回该节点帮助
func TestSetParentWithoutChildReturnsHelp(test *testing.T) {
	set, err := NewSet(&parentCommandRoot{})
	if err != nil {
		test.Fatal(err)
	}

	help, err := set.Run(context.Background(), &commandtype.Invocation{Raw: "/parent"}, nil)
	if err != nil || !strings.Contains(help, "父命令") || !strings.Contains(help, "echo") {
		test.Fatalf("父命令帮助未返回：%q, %v", help, err)
	}

	notice, err := set.Run(context.Background(), &commandtype.Invocation{Raw: "/parent echo"}, nil)
	if err != nil || !strings.Contains(notice, "缺少参数 <text>") || !strings.Contains(notice, "用法: /parent echo <text>") {
		test.Fatalf("叶子命令缺参应返回具体提示和帮助：%q, %v", notice, err)
	}

	notice, err = set.Run(context.Background(), &commandtype.Invocation{Raw: "/parent echo value extra"}, nil)
	if err != nil || !strings.Contains(notice, "存在多余参数") || !strings.Contains(notice, "用法: /parent echo <text>") {
		test.Fatalf("叶子命令多参应返回提示和帮助：%q, %v", notice, err)
	}
}

// TestSetNestedCommandMissingArgumentReturnsHelp 验证嵌套叶子命令缺参返回对应帮助
func TestSetNestedCommandMissingArgumentReturnsHelp(test *testing.T) {
	set, err := NewSet(&exampleCommandRoot{})
	if err != nil {
		test.Fatal(err)
	}

	notice, err := set.Run(test.Context(), &commandtype.Invocation{Raw: "/example call"}, nil)
	if err != nil || !strings.Contains(notice, "缺少参数 <text>") ||
		!strings.Contains(notice, "用法: /example call <text>") || !strings.Contains(notice, "调用能力") {
		test.Fatalf("嵌套命令缺少参数时应返回 SDK 帮助：%q, %v", notice, err)
	}
}

// TestSetExecutionErrorRemainsError 验证命令 Run 产生的业务错误不被包装为参数帮助
func TestSetExecutionErrorRemainsError(test *testing.T) {
	set, err := NewSet(&struct {
		Fail businessFailureCommand `cmd:"" name:"fail" help:"模拟业务失败"` // 失败命令
	}{})
	if err != nil {
		test.Fatal(err)
	}
	text, err := set.Run(test.Context(), &commandtype.Invocation{Raw: "/fail"}, &struct{}{})
	if text != "" || status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "业务参数被拒绝") {
		test.Fatalf("命令业务错误被误分类：%q, %v", text, err)
	}
}

// TestSetDuplicateAliases 验证同层主命令或子命令的别名不能产生歧义
func TestSetDuplicateAliases(test *testing.T) {
	for _, declaration := range []any{
		&struct {
			First  echoCommand `cmd:"" name:"first" aliases:"second"` // 与另一名称冲突
			Second echoCommand `cmd:"" name:"second"`                 // 冲突的名称
		}{},
		&struct {
			First  echoCommand `cmd:"" name:"first" aliases:"same"`  // 第一个别名
			Second echoCommand `cmd:"" name:"second" aliases:"same"` // 重复的别名
		}{},
		&struct {
			Parent struct {
				First  echoCommand `cmd:"" aliases:"duplicate"` // 第一个子命令别名
				Second echoCommand `cmd:"" name:"duplicate"`    // 与别名冲突的子命令
			} `cmd:""` // 父命令
		}{},
	} {
		if _, err := NewSet(declaration); err == nil {
			test.Fatalf("重复名称或别名必须在 Describe 前拒绝：%T", declaration)
		}
	}
}

// TestSetInheritedScope 验证子命令不能用 user 放宽父命令的管理员范围
func TestSetInheritedScope(test *testing.T) {
	set, err := NewSet(&struct {
		Admin struct {
			Echo echoCommand `cmd:"" scope:"user"` // 显式普通用户声明
		} `cmd:"" scope:"owner"` // 管理员父命令
	}{})
	if err != nil {
		test.Fatal(err)
	}
	if set.Schema().Roots[0].Children[0].Scope != commandtype.ScopeOwner {
		test.Fatal("子命令必须继承管理员范围")
	}
	_, err = set.Run(context.Background(), &commandtype.Invocation{Raw: "/admin"}, nil)
	if status.Code(err) != codes.PermissionDenied {
		test.Fatalf("管理员父命令不能在授权前显示帮助：%v", err)
	}
	sink := &commandSink{results: make(chan string, 1)}
	_, err = set.Run(context.Background(), &commandtype.Invocation{Raw: "/admin echo value"}, sink)
	if status.Code(err) != codes.PermissionDenied {
		test.Fatalf("子命令放宽了管理员范围：%v", err)
	}
}
