// Package label 声明联系人标签查询与管理能力
package label

import (
	"context"

	labeltype "github.com/golemwx/sdk/types/label"
)

// Ability 联系人标签能力
type Ability interface {
	// List 获取账号标签列表
	List(ctx context.Context) ([]*labeltype.Label, error)
	// Add 新增联系人标签
	Add(ctx context.Context, name string) (*labeltype.Label, error)
	// Delete 删除联系人标签
	Delete(ctx context.Context, ids []uint32) error
	// Update 修改标签名称
	Update(ctx context.Context, id uint32, name string) error
	// ModifyContactLabels 替换指定联系人的标签集合，空 ids 表示清空标签
	ModifyContactLabels(ctx context.Context, usernames []string, ids []uint32) error
}
