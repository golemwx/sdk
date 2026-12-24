// Package moments 声明朋友圈查询、发布、互动和管理能力
package moments

import (
	"context"

	momentstype "github.com/golemwx/sdk/types/moments"
)

// Ability 朋友圈能力接口
type Ability interface {
	// Timeline 获取朋友圈时间线
	Timeline(ctx context.Context, params *momentstype.TimelineParams) (*momentstype.TimelineResult, error)
	// UserPage 获取指定用户朋友圈
	UserPage(ctx context.Context, params *momentstype.UserPageParams) (*momentstype.UserPageResult, error)
	// Detail 查询单条朋友圈
	Detail(ctx context.Context, id uint64) (*momentstype.DetailResult, error)
	// Post 使用 CDN 返回的朋友圈媒体 URL 发布朋友圈
	Post(ctx context.Context, params *momentstype.PostParams) (*momentstype.PostResult, error)
	// Comment 发表评论或点赞
	Comment(ctx context.Context, params *momentstype.CommentParams) (*momentstype.CommentResult, error)
	// Operate 批量操作朋友圈
	Operate(ctx context.Context, operations []*momentstype.Operation) (*momentstype.OperateResult, error)
	// Sync 获取一页朋友圈互动同步
	Sync(ctx context.Context, key []byte) (*momentstype.SyncResult, error)
	// Delete 删除朋友圈
	Delete(ctx context.Context, id uint64) (*momentstype.OperateResult, error)
	// SetPrivacy 设置朋友圈公开状态
	SetPrivacy(ctx context.Context, id uint64, public bool) (*momentstype.OperateResult, error)
}
