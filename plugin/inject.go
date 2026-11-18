package plugin

import (
	"context"
	"fmt"
	"io"
	"reflect"

	"github.com/golemwx/sdk/capability"
	businessregistry "github.com/golemwx/sdk/internal/business"
	"github.com/golemwx/sdk/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// reflectMethod 检查可选生命周期方法是否存在
func reflectMethod(instance Plugin, name string) (reflect.Method, bool) {
	return reflect.TypeOf(instance).MethodByName(name)
}

// validPluginID 限制固定标识，避免路径和日志身份存在歧义
func validPluginID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, character := range id {
		if character != '-' && character != '_' && (character < 'a' || character > 'z') &&
			(character < 'A' || character > 'Z') && (character < '0' || character > '9') {
			return false
		}
	}
	return true
}

// bindings 保存当前实例绑定的 frame 能力
type bindings struct {
	abilities map[reflect.Type]any                // 当前连接上的能力实现
	save      func(context.Context, []byte) error // 配置保存通道
	closer    io.Closer                           // 反向连接
}

// discover 扫描直接字段，识别能力和唯一配置句柄
func discover(instance Plugin) (configHandle, error) {
	value := reflect.ValueOf(instance)
	if !value.IsValid() || value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Struct {
		return nil, status.Error(codes.InvalidArgument, "插件必须是非空结构体指针")
	}
	value = value.Elem()
	var found configHandle
	handleType := reflect.TypeFor[configHandle]()
	for index := range value.NumField() {
		field := value.Type().Field(index)
		if field.Type.Implements(handleType) {
			if !field.IsExported() || !value.Field(index).CanInterface() {
				return nil, fmt.Errorf("配置字段 %s 必须导出", field.Name)
			}
			if field.Type.Kind() != reflect.Pointer || value.Field(index).IsNil() {
				return nil, fmt.Errorf("配置字段 %s 必须使用 NewConfig 构造指针句柄", field.Name)
			}
			if found != nil {
				return nil, fmt.Errorf("插件只能声明一个配置句柄：%s", field.Name)
			}
			found = value.Field(index).Interface().(configHandle)
			if found.defaultTOML() == nil {
				return nil, fmt.Errorf("配置字段 %s 未完成构造", field.Name)
			}
		}
		if isAbility(field.Type) && (!field.IsExported() || !value.Field(index).CanSet()) {
			return nil, fmt.Errorf("能力字段 %s 必须导出", field.Name)
		}
	}
	return found, nil
}

// isAbility 查询固定映射，不按接口方法集合猜测能力类型
func isAbility(target reflect.Type) bool {
	return businessregistry.Supports(target) || target == reflect.TypeFor[session.Ability]() ||
		target == reflect.TypeFor[capability.Ability]()
}

// inject 在初始化时向所有匹配的字段注入同一连接的能力实现
func inject(instance Plugin, connection bindings) error {
	value := reflect.ValueOf(instance).Elem()
	for index := range value.NumField() {
		field := value.Type().Field(index)
		if !isAbility(field.Type) {
			continue
		}
		implementation, exists := connection.abilities[field.Type]
		if !exists || implementation == nil || reflect.ValueOf(implementation).Kind() == reflect.Pointer && reflect.ValueOf(implementation).IsNil() {
			return fmt.Errorf("frame 未提供字段 %s 对应的能力", field.Name)
		}
		value.Field(index).Set(reflect.ValueOf(implementation))
	}
	return nil
}
