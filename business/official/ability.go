// Package official 声明公众号关注、授权和文章操作能力
package official

import (
	"context"

	officialtype "github.com/golemwx/sdk/types/official"
)

// Ability 公众号能力接口
type Ability interface {
	// Follow 关注公众号
	Follow(ctx context.Context, username string) (*officialtype.VerifyResult, error)
	// Quit 取消关注公众号
	Quit(ctx context.Context, username string) (*officialtype.OperateResult, error)
	// MpGetA8Key 获取公众号 A8Key
	MpGetA8Key(ctx context.Context, url string) (*officialtype.A8KeyResult, error)
	// JSAPIPreVerify 预验证公众号 JSAPI
	JSAPIPreVerify(ctx context.Context, params *officialtype.JSAPIPreVerifyParams) (*officialtype.JSAPIPreVerifyResult, error)
	// OauthAuthorize 发起公众号 OAuth 授权
	OauthAuthorize(ctx context.Context, params *officialtype.OAuthParams) (*officialtype.OAuthResult, error)
	// ReadArticle 上报公众号文章阅读
	ReadArticle(ctx context.Context, url string) (*officialtype.ArticleResult, error)
	// LikeArticle 点赞公众号文章
	LikeArticle(ctx context.Context, url string) (*officialtype.ArticleResult, error)
}
