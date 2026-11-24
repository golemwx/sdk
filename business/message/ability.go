// Package message 声明插件与 frame 共用的消息业务能力
package message

import (
	"context"

	messagetype "github.com/golemwx/sdk/types/message"
)

// Ability 消息业务能力
type Ability interface {
	// Send 发送消息并返回回执
	Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error)
	// Revoke 撤回消息
	Revoke(ctx context.Context, receiver string, id uint64) error
}
