package command

import (
	"strings"
	"unicode"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lex 按空白分词，支持引号、空参数和反斜杠转义，移除一个前导斜杠
func lex(input string) ([]string, error) {
	var tokens []string
	var current strings.Builder
	var quote rune
	escaped, started := false, false
	for _, character := range input {
		switch {
		case escaped:
			current.WriteRune(character)
			escaped, started = false, true
		case character == '\\':
			escaped, started = true, true
		case quote != 0:
			if character == quote {
				quote = 0
			} else {
				current.WriteRune(character)
			}
		case character == '\'' || character == '"':
			quote, started = character, true
		case unicode.IsSpace(character):
			if started {
				tokens = append(tokens, current.String())
				current.Reset()
				started = false
			}
		default:
			current.WriteRune(character)
			started = true
		}
	}
	if escaped || quote != 0 {
		return nil, status.Error(codes.InvalidArgument, "命令的引号或转义未闭合")
	}
	if started {
		tokens = append(tokens, current.String())
	}
	if len(tokens) > 0 {
		tokens[0] = strings.TrimPrefix(tokens[0], "/")
	}
	return tokens, nil
}
