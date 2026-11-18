package plugin

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// decodeConfigValue 保留显式空集合并拒绝未知字段
func decodeConfigValue[T any](data []byte, target *T) error {
	var provided map[string]any
	if err := toml.Unmarshal(data, &provided); err != nil {
		return err
	}
	resetCollections(reflect.ValueOf(target).Elem(), provided)
	decoder := toml.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

// checkConfigType 限定为可通过 TOML 独立复制的纯数据结构
func checkConfigType(target reflect.Type, stack map[reflect.Type]bool) error {
	if target == reflect.TypeFor[time.Time]() {
		return nil
	}
	if stack[target] {
		return fmt.Errorf("不支持递归配置类型 %s", target)
	}
	stack[target] = true
	defer delete(stack, target)
	switch target.Kind() {
	case reflect.Struct:
		for field := range target.Fields() {
			if !field.IsExported() {
				return fmt.Errorf("配置字段 %s 必须导出", field.Name)
			}
			if err := checkConfigType(field.Type, stack); err != nil {
				return fmt.Errorf("配置字段 %s：%w", field.Name, err)
			}
		}
	case reflect.Map:
		if target.Key().Kind() != reflect.String {
			return fmt.Errorf("配置 map 的键必须是字符串")
		}
		return checkConfigType(target.Elem(), stack)
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return checkConfigType(target.Elem(), stack)
	case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
	default:
		return fmt.Errorf("不支持配置类型 %s", target)
	}
	return nil
}

// resetCollections 让显式提供的集合整体替换，缺失的普通字段仍继承默认值
func resetCollections(target reflect.Value, provided map[string]any) {
	for target.Kind() == reflect.Pointer {
		if target.IsNil() {
			return
		}
		target = target.Elem()
	}
	if target.Kind() != reflect.Struct {
		return
	}
	for index := range target.NumField() {
		field := target.Type().Field(index)
		name, _, _ := strings.Cut(field.Tag.Get("toml"), ",")
		if name == "-" {
			continue
		}
		value := target.Field(index)
		if field.Anonymous && name == "" {
			for value.Kind() == reflect.Pointer {
				if value.IsNil() {
					break
				}
				value = value.Elem()
			}
			if value.IsValid() && value.Kind() == reflect.Struct {
				resetCollections(value, provided)
			}
			continue
		}
		if name == "" {
			name = field.Name
		}
		input, exists := providedValue(provided, name)
		if !exists {
			continue
		}
		for value.Kind() == reflect.Pointer {
			if value.IsNil() {
				value.Set(reflect.New(value.Type().Elem()))
			}
			value = value.Elem()
		}
		if value.Kind() == reflect.Map {
			value.Set(reflect.MakeMap(value.Type()))
		} else if value.Kind() == reflect.Slice {
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		} else if nested, ok := input.(map[string]any); ok {
			resetCollections(value, nested)
		}
	}
}

// providedValue 按 TOML 解码器的字段规则查找输入值
func providedValue(provided map[string]any, name string) (any, bool) {
	if value, exists := provided[name]; exists {
		return value, true
	}
	for key, value := range provided {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return nil, false
}

// configDecodeReason 只保留字段路径，不回显包含密钥的原始文本
func configDecodeReason(err error) string {
	if missing, ok := errors.AsType[*toml.StrictMissingError](err); ok {
		fields := make([]string, 0, len(missing.Errors))
		for _, item := range missing.Errors {
			fields = append(fields, strings.Join(item.Key(), "."))
		}
		return "未知字段 " + strings.Join(fields, "、")
	}
	if decode, ok := errors.AsType[*toml.DecodeError](err); ok && len(decode.Key()) > 0 {
		return "字段 " + strings.Join(decode.Key(), ".")
	}
	return "请检查 TOML 格式"
}
