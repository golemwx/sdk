// Package contact 声明联系人查询与管理能力
package contact

import (
	"context"

	"github.com/golemwx/sdk/types/contact"
)

// Ability 联系人能力接口
type Ability interface {
	// Get 按键查询缓存联系人, 支持前缀：username::（默认）、nickname::、remark::
	Get(ctx context.Context, key string) (*contacttype.Contact, error)
	// List 获取联系人列表
	List(ctx context.Context) ([]*contacttype.Contact, error)
	// SetRemark 设置联系人备注
	SetRemark(ctx context.Context, key string, remark string) error
	// Search 搜索联系人
	Search(ctx context.Context, key string) (*contacttype.Contact, error)
	// BlacklistAdd 添加到黑名单
	BlacklistAdd(ctx context.Context, key string) error
	// BlacklistRemove 从黑名单中移除
	BlacklistRemove(ctx context.Context, key string) error
	// Delete 删除联系人
	Delete(ctx context.Context, key string) error
	// GetOwner 获取机器人管理员
	GetOwner(ctx context.Context) (*contacttype.Contact, error)
}
