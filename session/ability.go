// Package session 声明联系人或整群会话的独占租约能力
package session

import (
	"context"
	"time"

	sessiontype "github.com/golemwx/sdk/types/session"
)

// Ability 在 frame 中申请、显式续期及释放当前插件持有的租约
type Ability interface {
	// Acquire 申请目标联系人的独占租约，已有有效租约时失败
	Acquire(ctx context.Context, target string, ttl time.Duration) (*sessiontype.Lease, error)
	// Renew 从当前时间延长自己的租约，消息处理不会自动续期
	Renew(ctx context.Context, id string, ttl time.Duration) (*sessiontype.Lease, error)
	// Release 释放自己的租约，不触发到期通知
	Release(ctx context.Context, id string) error
}
