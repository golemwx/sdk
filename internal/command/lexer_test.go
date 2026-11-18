package command

import (
	"reflect"
	"testing"
)

// TestLex 验证微信命令的引号、转义与空参数规则
func TestLex(test *testing.T) {
	for _, scenario := range []struct {
		name    string   // 用例名称
		input   string   // 输入文本
		want    []string // 预期参数
		invalid bool     // 是否非法
	}{
		{name: "quotes and empty", input: `/echo "a b" ''`, want: []string{"echo", "a b", ""}},
		{name: "escape", input: `/echo a\ b`, want: []string{"echo", "a b"}},
		{name: "unclosed quote", input: `/echo 'a`, invalid: true},
		{name: "unclosed escape", input: `/echo a\`, invalid: true},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			actual, err := lex(scenario.input)
			if (err != nil) != scenario.invalid || !reflect.DeepEqual(actual, scenario.want) {
				test.Fatalf("分词结果 %v %v，期望 %v", actual, err, scenario.want)
			}
		})
	}
}
