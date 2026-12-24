// Package official 包装公众号业务 RPC
package official

import (
	"context"

	officialability "github.com/golemwx/sdk/business/official"
	"github.com/golemwx/sdk/internal/fault"
	officialrpc "github.com/golemwx/sdk/internal/rpc/official"
	officialtype "github.com/golemwx/sdk/types/official"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开公众号能力
type Client struct {
	remote officialrpc.ServiceClient // 生成的传输客户端
}

var _ officialability.Ability = (*Client)(nil)

// NewClient 构造连接上的公众号能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: officialrpc.NewServiceClient(connection)}
}

// Follow 关注公众号
func (client *Client) Follow(ctx context.Context, username string) (*officialtype.VerifyResult, error) {
	if err := fault.Context(ctx, "official.follow"); err != nil {
		return nil, err
	}
	response, err := client.remote.Follow(ctx, &officialrpc.FollowRequest{Username: username})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号关注结果不能为空")
}

// Quit 取消关注公众号
func (client *Client) Quit(ctx context.Context, username string) (*officialtype.OperateResult, error) {
	if err := fault.Context(ctx, "official.quit"); err != nil {
		return nil, err
	}
	response, err := client.remote.Quit(ctx, &officialrpc.QuitRequest{Username: username})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号取消关注结果不能为空")
}

// MpGetA8Key 获取公众号 A8Key
func (client *Client) MpGetA8Key(ctx context.Context, url string) (*officialtype.A8KeyResult, error) {
	if err := fault.Context(ctx, "official.mp_get_a8_key"); err != nil {
		return nil, err
	}
	response, err := client.remote.MpGetA8Key(ctx, &officialrpc.MpGetA8KeyRequest{URL: url})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号 A8Key 结果不能为空")
}

// JSAPIPreVerify 预验证公众号 JSAPI
func (client *Client) JSAPIPreVerify(ctx context.Context, params *officialtype.JSAPIPreVerifyParams) (*officialtype.JSAPIPreVerifyResult, error) {
	if err := fault.Context(ctx, "official.jsapi_pre_verify"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "公众号 JSAPI 预验证参数不能为空")
	}
	response, err := client.remote.JSAPIPreVerify(ctx, &officialrpc.JSAPIPreVerifyRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号 JSAPI 预验证结果不能为空")
}

// OauthAuthorize 发起公众号 OAuth 授权
func (client *Client) OauthAuthorize(ctx context.Context, params *officialtype.OAuthParams) (*officialtype.OAuthResult, error) {
	if err := fault.Context(ctx, "official.oauth_authorize"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "公众号 OAuth 授权参数不能为空")
	}
	response, err := client.remote.OauthAuthorize(ctx, &officialrpc.OauthAuthorizeRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号 OAuth 授权结果不能为空")
}

// ReadArticle 上报公众号文章阅读
func (client *Client) ReadArticle(ctx context.Context, url string) (*officialtype.ArticleResult, error) {
	if err := fault.Context(ctx, "official.read_article"); err != nil {
		return nil, err
	}
	response, err := client.remote.ReadArticle(ctx, &officialrpc.ReadArticleRequest{URL: url})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号文章阅读结果不能为空")
}

// LikeArticle 点赞公众号文章
func (client *Client) LikeArticle(ctx context.Context, url string) (*officialtype.ArticleResult, error) {
	if err := fault.Context(ctx, "official.like_article"); err != nil {
		return nil, err
	}
	response, err := client.remote.LikeArticle(ctx, &officialrpc.LikeArticleRequest{URL: url})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "公众号文章点赞结果不能为空")
}

// requireResult 检查下游返回的必选结果
func requireResult[T any](result *T, message string) (*T, error) {
	if result == nil {
		return nil, status.Error(codes.Internal, message)
	}
	return result, nil
}
