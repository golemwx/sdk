package official

import (
	"context"

	officialability "github.com/golemwx/sdk/business/official"
	officialrpc "github.com/golemwx/sdk/internal/rpc/official"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将公众号业务交给 frame
type server struct {
	officialrpc.UnimplementedServiceServer                         // 服务基础实现
	implementation                         officialability.Ability // frame 公众号实现
}

var _ officialrpc.ServiceServer = (*server)(nil)

// Register 注册公众号业务服务
func Register(target *grpc.Server, implementation officialability.Ability) {
	if implementation != nil {
		officialrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// Follow 关注公众号
func (server *server) Follow(ctx context.Context, request *officialrpc.FollowRequest) (*officialrpc.FollowResponse, error) {
	result, err := server.implementation.Follow(ctx, request.GetUsername())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号关注结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.FollowResponse{Result: result}, nil
}

// Quit 取消关注公众号
func (server *server) Quit(ctx context.Context, request *officialrpc.QuitRequest) (*officialrpc.QuitResponse, error) {
	result, err := server.implementation.Quit(ctx, request.GetUsername())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号取消关注结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.QuitResponse{Result: result}, nil
}

// MpGetA8Key 获取公众号 A8Key
func (server *server) MpGetA8Key(ctx context.Context, request *officialrpc.MpGetA8KeyRequest) (*officialrpc.MpGetA8KeyResponse, error) {
	result, err := server.implementation.MpGetA8Key(ctx, request.GetURL())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号 A8Key 结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.MpGetA8KeyResponse{Result: result}, nil
}

// JSAPIPreVerify 预验证公众号 JSAPI
func (server *server) JSAPIPreVerify(ctx context.Context, request *officialrpc.JSAPIPreVerifyRequest) (*officialrpc.JSAPIPreVerifyResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "公众号 JSAPI 预验证参数不能为空")
	}
	result, err := server.implementation.JSAPIPreVerify(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号 JSAPI 预验证结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.JSAPIPreVerifyResponse{Result: result}, nil
}

// OauthAuthorize 发起公众号 OAuth 授权
func (server *server) OauthAuthorize(ctx context.Context, request *officialrpc.OauthAuthorizeRequest) (*officialrpc.OauthAuthorizeResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "公众号 OAuth 授权参数不能为空")
	}
	result, err := server.implementation.OauthAuthorize(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号 OAuth 授权结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.OauthAuthorizeResponse{Result: result}, nil
}

// ReadArticle 上报公众号文章阅读
func (server *server) ReadArticle(ctx context.Context, request *officialrpc.ReadArticleRequest) (*officialrpc.ReadArticleResponse, error) {
	result, err := server.implementation.ReadArticle(ctx, request.GetURL())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号文章阅读结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.ReadArticleResponse{Result: result}, nil
}

// LikeArticle 点赞公众号文章
func (server *server) LikeArticle(ctx context.Context, request *officialrpc.LikeArticleRequest) (*officialrpc.LikeArticleResponse, error) {
	result, err := server.implementation.LikeArticle(ctx, request.GetURL())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "公众号文章点赞结果不能为空")
	if err != nil {
		return nil, err
	}
	return &officialrpc.LikeArticleResponse{Result: result}, nil
}
