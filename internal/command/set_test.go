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

// echoCommand 保存一次命令的参数
type echoCommand struct {
	Text string `arg:"" help:"文本"` // 文本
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
	sink := &commandSink{results: make(chan string, 1)}
	_, err = set.Run(context.Background(), &commandtype.Invocation{Raw: "/admin echo value"}, sink)
	if status.Code(err) != codes.PermissionDenied {
		test.Fatalf("子命令放宽了管理员范围：%v", err)
	}
}
