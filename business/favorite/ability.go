// Package favorite 声明收藏查询、同步和管理能力
package favorite

import (
	"context"

	favoritetype "github.com/golemwx/sdk/types/favorite"
)

// Ability 收藏业务能力
type Ability interface {
	// GetInfo 获取收藏空间信息
	GetInfo(ctx context.Context) (*favoritetype.Info, error)
	// BatchGetItems 批量获取收藏内容
	BatchGetItems(ctx context.Context, ids []int32) (*favoritetype.BatchGetResult, error)
	// BatchDelete 批量删除收藏并返回逐项结果
	BatchDelete(ctx context.Context, ids []int32) (*favoritetype.BatchDeleteResult, error)
	// Sync 获取一页收藏变更，后续调用由调用方传入返回的游标
	Sync(ctx context.Context, key []byte) (*favoritetype.SyncResult, error)
	// Share 分享收藏并返回分享链接
	Share(ctx context.Context, receiver string, ids []uint32, scene uint32) (*favoritetype.ShareResult, error)
	// CheckCDN 检查收藏媒体是否已存在
	CheckCDN(ctx context.Context, items []*favoritetype.CDNItem) (*favoritetype.CheckCDNResult, error)
}
