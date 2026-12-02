package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"text/template"
	"unicode/utf8"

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

// customHelpTemplate 统一生成聊天命令的参数用法与子命令树
const customHelpTemplate = `  {{ .Model.Name }} - {{ .Model.Help }}

📟 用法: /{{ .Model.FullPath }}{{ if .Commands }} <command>{{ end }}{{ formatArgs .Args }}{{ if .Flags }} [flags]{{ end }}
{{ if .Args -}}
📝 参数 (Arguments):
{{- range .Args }}
  {{ .Name | printf "%-15s" }} {{ .Help }}{{ if .Required }} (必填){{ end }}{{ if .HasDefault }} (默认: {{ .Default }}){{ end }}
{{- end }}
{{ end }}
{{ if .Flags -}}
ℹ️ 参数选项 (Flags):
{{- range .Flags }}
{{- range . }}
  {{ if .Short }}-{{ .Short | printf "%c" }}, {{ else }}    {{ end }}--{{ .Name }}{{ if not .IsBool }} <{{ .FormatPlaceHolder }}>{{ end }}  {{ .Help }}{{ if .HasDefault }} (默认: {{ .Default }}){{ end }}
{{- end }}
{{- end }}
{{- end -}}
{{ if .Commands -}}
🎯 子命令树 (Commands):
{{- range $i, $cmd := .Commands }}
{{- $isLast := eq $i (sub (len $.Commands) 1) }}
{{- template "cmdTree" dict "Node" $cmd "Prefix" "  " "IsLast" $isLast "PadWidth" $.TreePadWidth }}
{{- end }}

📢 提示: 使用 "/{{ .Model.FullPath }} <command> --help" 查看单条子命令详情。
{{ end }}

{{- define "cmdTree" -}}
{{- if not .Node.Hidden }}
{{- $branch := ternary .IsLast "└── " "├── " -}}
{{- $args := formatArgs .Node.Positional -}}
{{- $left := printf "%s%s/%s%s" .Prefix $branch .Node.FullPath $args }}
{{ padRight $left .PadWidth }}  {{ .Node.Help }}
{{- $nextPrefix := printf "%s%s" .Prefix (ternary .IsLast "    " "│   ") }}
{{- range .Node.Flags }}
{{- $flagLeft := printf "%s  [flag] %s--%s" $nextPrefix (formatShort .Short) .Name }}
{{ padRight $flagLeft $.PadWidth }}  {{ .Help }}
{{- end }}
{{- $children := visibleChildren .Node.Children }}
{{- range $i, $child := $children }}
{{- $childIsLast := eq $i (sub (len $children) 1) }}
{{- template "cmdTree" dict "Node" $child "Prefix" $nextPrefix "IsLast" $childIsLast "PadWidth" $.PadWidth }}
{{- end }}
{{- end -}}
{{- end -}}`

// formatPositional 按必填性生成位置参数的帮助占位文本
func formatPositional(args []*kong.Positional) string {
	var b strings.Builder
	for _, a := range args {
		if a.Required {
			b.WriteString(" <")
		} else {
			b.WriteString(" [<")
		}
		b.WriteString(a.Name)
		if a.Required {
			b.WriteString(">")
		} else {
			b.WriteString(">]")
		}
	}
	return b.String()
}

// calcMaxTreeWidth 计算可见命令及其选项的最大字符宽度
func calcMaxTreeWidth(nodes []*kong.Node, prefix string) int {
	maxW := 0
	var visible []*kong.Node
	for _, n := range nodes {
		if !n.Hidden {
			visible = append(visible, n)
		}
	}

	for i, n := range visible {
		isLast := i == len(visible)-1
		branch := "├── "
		if isLast {
			branch = "└── "
		}

		// 计算当前命令行的左侧字符长度
		left := prefix + branch + "/" + n.FullPath() + formatPositional(n.Positional)
		if w := utf8.RuneCountInString(left); w > maxW {
			maxW = w
		}

		nextPrefix := prefix + "│   "
		if isLast {
			nextPrefix = prefix + "    "
		}

		// 如果打印子命令的 Flags，也将其纳入最大宽度计算
		for _, f := range n.Flags {
			shortStr := ""
			if f.Short != 0 {
				shortStr = fmt.Sprintf("-%c, ", f.Short)
			}
			flagLeft := fmt.Sprintf("%s  [flag] %s--%s", nextPrefix, shortStr, f.Name)
			if w := utf8.RuneCountInString(flagLeft); w > maxW {
				maxW = w
			}
		}

		// 递归计算子节点最大宽度
		if childW := calcMaxTreeWidth(n.Children, nextPrefix); childW > maxW {
			maxW = childW
		}
	}
	return maxW
}

// CustomHelpPrinter 将当前命令的帮助写入 Kong 配置的输出目标
func CustomHelpPrinter(options kong.HelpOptions, ctx *kong.Context) error {
	funcMap := template.FuncMap{
		"sub": func(a, b int) int { return a - b },
		"ternary": func(cond bool, trueVal, falseVal string) string {
			if cond {
				return trueVal
			}
			return falseVal
		},
		"formatArgs": formatPositional,
		"formatShort": func(r rune) string {
			if r != 0 {
				return fmt.Sprintf("-%c, ", r)
			}
			return ""
		},
		// 按字符数（Rune）右侧补齐空格，解决中文和制表符对齐问题
		"padRight": func(str string, width int) string {
			runeLen := utf8.RuneCountInString(str)
			if runeLen >= width {
				return str
			}
			return str + strings.Repeat(" ", width-runeLen)
		},
		"dict": func(values ...any) (map[string]any, error) {
			if len(values)%2 != 0 {
				return nil, errors.New("dict 参数必须成对出现")
			}
			m := make(map[string]any, len(values)/2)
			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					return nil, errors.New("dict 的 key 必须是 string")
				}
				m[key] = values[i+1]
			}
			return m, nil
		},
		"visibleChildren": func(children []*kong.Node) []*kong.Node {
			var res []*kong.Node
			for _, c := range children {
				if !c.Hidden {
					res = append(res, c)
				}
			}
			return res
		},
	}

	tmpl, err := template.New("help").Funcs(funcMap).Parse(customHelpTemplate)
	if err != nil {
		return err
	}

	node := ctx.Selected()
	if node == nil {
		node = ctx.Model.Node
	}

	var visibleCmds []*kong.Node
	for _, c := range node.Children {
		if !c.Hidden {
			visibleCmds = append(visibleCmds, c)
		}
	}

	// 动态计算整棵树的左侧最大列宽（默认加上 2 个基础缩进）
	maxWidth := calcMaxTreeWidth(visibleCmds, "  ")

	data := map[string]any{
		"App":          ctx.Model,
		"Model":        node,
		"Args":         node.Positional,
		"Flags":        node.AllFlags(true),
		"Commands":     visibleCmds,
		"TreePadWidth": maxWidth,
	}

	return tmpl.Execute(ctx.Stdout, data)
}

// newParser 构造不访问进程参数且不退出进程的解析器
func newParser(root reflect.Type, output io.Writer) (*kong.Kong, error) {
	return kong.New(reflect.New(root).Interface(), kong.Name(""), kong.Writers(output, output), kong.NoDefaultHelp(), kong.Help(CustomHelpPrinter), kong.Exit(func(int) {}))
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

// Run 为本次消息创建解析器并执行，帮助和参数提示通过返回值交给 frame
func (set *Set) Run(ctx context.Context, invocation *commandtype.Invocation, instance any, bindings ...any) (string, error) {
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
		rootTrace, _ := kong.Trace(parser, nil)
		return set.argumentNotice(rootTrace, err)
	}
	for _, path := range trace.Path {
		if path.Command != nil && path.Command.Tag.Get("scope") == "owner" && !invocation.Owner {
			return "", status.Error(codes.PermissionDenied, "仅管理员可以执行此命令")
		}
	}
	traceSelected := trace.Selected()
	if help || traceSelected != nil && len(traceSelected.Children) > 0 {
		if err := trace.PrintUsage(false); err != nil {
			return "", err
		}
		return strings.TrimSpace(output.String()), nil
	}
	call, err := parser.Parse(arguments)
	if err != nil {
		return set.argumentNotice(parseErrorContext(err), err)
	}
	selected := call.Selected()
	if selected == nil {
		return "", status.Error(codes.NotFound, "命令不存在")
	}
	for node := selected; node != nil; node = node.Parent {
		if err := validate.Validate(node.Target.Interface(), commandFields(node.Target, node.Children)...); err != nil {
			return set.argumentNotice(trace, err)
		}
	}
	call.BindTo(ctx, (*context.Context)(nil))
	call.Bind(append([]any{instance, invocation}, bindings...)...)
	return "", call.Run()
}

// commandFields 找出当前节点的子命令字段，避免递归校验未选中的命令
func commandFields(value reflect.Value, children []*kong.Node) []string {
	value = reflect.Indirect(value)
	if value.Kind() != reflect.Struct {
		return nil
	}

	fields := []string{}
	for index := range value.NumField() {
		field := value.Field(index)
		declaration := value.Type().Field(index)
		if !field.CanInterface() {
			continue
		}

		matched := false
		for _, child := range children {
			if reflect.Indirect(field) == child.Target {
				fields = append(fields, declaration.Name)
				matched = true
				break
			}
		}
		if matched {
			continue
		}

		_, embedded := declaration.Tag.Lookup("embed")
		if declaration.Anonymous || embedded || strings.Contains(","+declaration.Tag.Get("kong")+",", ",embed,") {
			for _, nested := range commandFields(field, children) {
				fields = append(fields, declaration.Name+"."+nested)
			}
		}
	}
	return fields
}

// argumentNotice 将 Kong 参数错误转成统一模板的提示，不把用户输入错误伪装成插件执行失败
func (set *Set) argumentNotice(trace *kong.Context, err error) (string, error) {
	if trace == nil {
		return "", status.Error(codes.InvalidArgument, fmt.Sprintf("命令参数无效：%v", err))
	}

	reason := "命令参数无效：" + err.Error()
	if selected := trace.Selected(); selected != nil {
		for _, positional := range selected.Positional {
			if positional.Required && !positional.Set {
				reason = "缺少参数 <" + positional.Name + ">"
				break
			}
		}
	}
	if strings.HasPrefix(reason, "命令参数无效：") {
		switch {
		case strings.Contains(err.Error(), "unknown command"):
			reason = "未知子命令"
		case strings.Contains(err.Error(), "unknown flag"):
			reason = "未知参数"
		case strings.Contains(err.Error(), "unexpected argument"):
			reason = "存在多余参数"
		}
	}

	var output bytes.Buffer
	trace.Kong.Stdout = &output
	trace.Kong.Stderr = &output
	if printErr := trace.PrintUsage(false); printErr != nil {
		return "", status.Error(codes.Internal, "生成命令参数帮助失败")
	}
	usage := strings.TrimSpace(output.String())
	if usage == "" {
		return reason, nil
	}
	return reason + "\n" + usage, nil
}

// parseErrorContext 读取 Kong 错误中保存的精确解析位置
func parseErrorContext(err error) *kong.Context {
	parseError, ok := errors.AsType[*kong.ParseError](err)
	if ok {
		return parseError.Context
	}
	return nil
}
