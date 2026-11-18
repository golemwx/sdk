// Package capability 声明经 frame 路由的全局插件能力调用
package capability

import (
	"context"

	capabilitytype "github.com/golemwx/sdk/types/capability"
)

// MaxPayloadBytes 限制单次能力请求与结果，不通过内联调用传递大媒体
const MaxPayloadBytes = 4 << 20

// Ability 按全局能力名调用唯一提供者，失败不自动切换提供者
type Ability interface {
	// Call 发送带格式标识的字节载荷并返回同类结果
	Call(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error)
}
