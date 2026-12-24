// Package message 声明插件与 frame 共用的消息业务能力
package message

import (
	"context"

	messagetype "github.com/golemwx/sdk/types/message"
)

// Ability 消息业务能力
type Ability interface {
	// Send 发送消息并返回回执
	//
	// 文本引用回复通过 Message.Quote 携带完整原消息元数据，复用现有字段承载 Core QuoteReference
	// Quote.Type/ID/Content/Timestamp 对应 type/new_id/content/create_time
	// Quote.Sender.Username 对应 fromusr，Quote.Member.Username 对应 chatusr
	// Quote.Sender.Nickname 对应 display_name，现有结构不承载 Source
	// 图片、视频和表情引用回复仍只使用 Quote.ID 作为 referID
	Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error)
	// Revoke 撤回消息
	Revoke(ctx context.Context, receiver string, id uint64) error
}
