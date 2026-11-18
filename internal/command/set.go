package command

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/alecthomas/kong"
	"github.com/golemwx/sdk/internal/fault"
	"github.com/golemwx/sdk/internal/validate"
	commandtype "github.com/golemwx/sdk/types/command"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// Set 只保存不可变命令声明，每次执行创建独立参数对象
type Set struct {
	root   reflect.Type      // 结构体声明类型
	schema *commandtype.Spec // 公共命令描述
}

// newParser 构造不访问进程参数且不退出进程的解析器
func newParser(root reflect.Type, output io.Writer) (*kong.Kong, error) {
	return kong.New(reflect.New(root).Interface(), kong.Name("golem"), kong.Writers(output, output), kong.NoDefaultHelp(), kong.Exit(func(int) {}))
}

// NewSet 从结构体声明提取公共命令描述
func NewSet(declaration any) (*Set, error) {
	if declaration == nil {
		return nil, status.Error(codes.InvalidArgument, "命令声明为空")
	}
	root := reflect.TypeOf(declaration)
	if root.Kind() == reflect.Pointer {
		if reflect.ValueOf(declaration).IsNil() {
			return nil, status.Error(codes.InvalidArgument, "命令声明不能是空指针")
		}
		root = root.Elem()
	}
	if root.Kind() != reflect.Struct {
		return nil, status.Error(codes.InvalidArgument, "命令声明必须是结构体")
	}
	parser, err := newParser(root, io.Discard)
	if err != nil {
		return nil, err
	}
	roots, err := describeNodes(parser.Model.Children, commandtype.ScopeUser)
	if err != nil {
		return nil, err
	}
	schema := &commandtype.Spec{Roots: roots}
	if len(schema.Roots) == 0 {
		return nil, status.Error(codes.InvalidArgument, "至少声明一个主命令")
	}
	return &Set{root: root, schema: schema}, nil
}

// describeNodes 在同一层检查名称和别名，避免同一输入匹配多个节点
func describeNodes(sources []*kong.Node, inherited commandtype.Scope) ([]*commandtype.Node, error) {
	seen := make(map[string]bool)
	nodes := make([]*commandtype.Node, 0, len(sources))
	for _, source := range sources {
		for _, name := range append([]string{source.Name}, source.Aliases...) {
			if name == "" || strings.ContainsAny(name, " \t\r\n/") || seen[name] {
				return nil, status.Error(codes.InvalidArgument, "命令名称或别名无效、重复："+name)
			}
			seen[name] = true
		}
		node, err := describeNode(source, inherited)
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

// describeNode 从 Kong 模型提取描述并继承管理员范围
func describeNode(source *kong.Node, inherited commandtype.Scope) (*commandtype.Node, error) {
	scope := inherited
	switch source.Tag.Get("scope") {
	case "", "user":
	case "owner":
		scope = commandtype.ScopeOwner
	default:
		return nil, status.Error(codes.InvalidArgument, "无效的命令执行范围")
	}
	node := &commandtype.Node{Name: source.Name, Aliases: source.Aliases, Help: source.Help, Scope: scope}
	for _, flag := range source.Flags {
		if flag.Name == "help" || flag.Short == 'h' {
			return nil, status.Error(codes.InvalidArgument, "help 和 h 保留用于命令帮助")
		}
		argument := describeArgument(flag.Value)
		if flag.Short != 0 {
			argument.Short = string(flag.Short)
		}
		node.Arguments = append(node.Arguments, argument)
	}
	for _, positional := range source.Positional {
		argument := describeArgument(positional)
		argument.Positional = true
		node.Arguments = append(node.Arguments, argument)
	}
	children, err := describeNodes(source.Children, scope)
	if err != nil {
		return nil, err
	}
	node.Children = children
	return node, nil
}

// describeArgument 提取参数类型与校验提示
func describeArgument(value *kong.Value) *commandtype.Argument {
	return &commandtype.Argument{Name: value.Name, Type: value.Target.Type().String(), Required: value.Required,
		Repeated: value.IsSlice(), Default: value.Default, Values: value.EnumSlice(), Help: value.Help}
}

// Schema 返回命令描述副本
func (set *Set) Schema() *commandtype.Spec {
	return proto.Clone(set.schema).(*commandtype.Spec)
}

// Run 为本次消息创建解析器并执行，帮助文本通过返回值交给 frame
func (set *Set) Run(ctx context.Context, invocation *commandtype.Invocation, instance any) (string, error) {
	if err := fault.Context(ctx, "command.run"); err != nil {
		return "", err
	}
	if invocation == nil {
		return "", status.Error(codes.InvalidArgument, "命令调用不能为空")
	}
	tokens, err := lex(invocation.Raw)
	if err != nil {
		return "", err
	}
	var output bytes.Buffer
	parser, err := newParser(set.root, &output)
	if err != nil {
		return "", err
	}
	help := false
	arguments := make([]string, 0, len(tokens))
	flags := true
	for _, token := range tokens {
		if flags && (token == "--help" || token == "-h") {
			help = true
			continue
		}
		if token == "--" {
			flags = false
		}
		arguments = append(arguments, token)
	}
	trace, err := kong.Trace(parser, arguments)
	if err != nil {
		return "", err
	}
	for _, path := range trace.Path {
		if path.Command != nil && path.Command.Tag.Get("scope") == "owner" && !invocation.Owner {
			return "", status.Error(codes.PermissionDenied, "仅管理员可以执行此命令")
		}
	}
	if help {
		if err := trace.PrintUsage(false); err != nil {
			return "", err
		}
		return strings.TrimSpace(output.String()), nil
	}
	call, err := parser.Parse(arguments)
	if err != nil {
		return "", status.Error(codes.InvalidArgument, fmt.Sprintf("命令参数无效：%v", err))
	}
	selected := call.Selected()
	if selected == nil {
		return "", status.Error(codes.NotFound, "命令不存在")
	}
	if err := validate.Validate(selected.Target.Interface()); err != nil {
		return "", status.Error(codes.InvalidArgument, err.Error())
	}
	call.BindTo(ctx, (*context.Context)(nil))
	call.Bind(instance, invocation)
	return "", call.Run()
}
