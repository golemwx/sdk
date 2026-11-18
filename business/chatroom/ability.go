// Package chatroom 声明群组查询能力
package chatroom

import (
	"context"

	"github.com/golemwx/sdk/types/chatroom"
)

// Ability 群组能力接口
type Ability interface {
	// Members 获取群成员列表
	Members(ctx context.Context, chatroom string) ([]*chatroomtype.Member, error)
}
