package official

import (
	"context"
	"net"
	"testing"
	"time"

	officialability "github.com/golemwx/sdk/business/official"
	"github.com/golemwx/sdk/internal/transport"
	officialtype "github.com/golemwx/sdk/types/official"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// officialImplementation 记录公众号 RPC 参数并返回公开结果
type officialImplementation struct {
	calls   []string // 收到的业务调用
	url     string   // 收到的地址
	missing bool     // 返回空结果
}

// Follow 返回关注结果
func (implementation *officialImplementation) Follow(ctx context.Context, username string) (*officialtype.VerifyResult, error) {
	implementation.calls = append(implementation.calls, "Follow")
	if implementation.missing {
		return nil, nil
	}
	return &officialtype.VerifyResult{Username: username}, nil
}

// Quit 返回取消关注结果
func (implementation *officialImplementation) Quit(ctx context.Context, username string) (*officialtype.OperateResult, error) {
	implementation.calls = append(implementation.calls, "Quit")
	return &officialtype.OperateResult{Code: 1}, nil
}

// MpGetA8Key 返回 A8Key 结果
func (implementation *officialImplementation) MpGetA8Key(ctx context.Context, url string) (*officialtype.A8KeyResult, error) {
	implementation.calls = append(implementation.calls, "MpGetA8Key")
	implementation.url = url
	return &officialtype.A8KeyResult{FullURL: url, A8Key: "key"}, nil
}

// JSAPIPreVerify 返回预验证结果
func (implementation *officialImplementation) JSAPIPreVerify(ctx context.Context, params *officialtype.JSAPIPreVerifyParams) (*officialtype.JSAPIPreVerifyResult, error) {
	implementation.calls = append(implementation.calls, "JSAPIPreVerify")
	implementation.url = params.GetURL()
	return &officialtype.JSAPIPreVerifyResult{AppNickname: "app"}, nil
}

// OauthAuthorize 返回 OAuth 结果
func (implementation *officialImplementation) OauthAuthorize(ctx context.Context, params *officialtype.OAuthParams) (*officialtype.OAuthResult, error) {
	implementation.calls = append(implementation.calls, "OauthAuthorize")
	implementation.url = params.GetURL()
	return &officialtype.OAuthResult{RedirectURL: "https://example.test/redirect"}, nil
}

// ReadArticle 返回文章阅读结果
func (implementation *officialImplementation) ReadArticle(ctx context.Context, url string) (*officialtype.ArticleResult, error) {
	implementation.calls = append(implementation.calls, "ReadArticle")
	implementation.url = url
	return &officialtype.ArticleResult{ResponseBody: "read"}, nil
}

// LikeArticle 返回文章点赞结果
func (implementation *officialImplementation) LikeArticle(ctx context.Context, url string) (*officialtype.ArticleResult, error) {
	implementation.calls = append(implementation.calls, "LikeArticle")
	implementation.url = url
	return &officialtype.ArticleResult{ResponseBody: "like"}, nil
}

// connectOfficialService 建立经过真实编解码和错误拦截器的内存连接
func connectOfficialService(test *testing.T, implementation officialability.Ability) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///official-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		server.Stop()
		_ = listener.Close()
		<-done
		test.Fatal(err)
	}
	test.Cleanup(func() {
		_ = connection.Close()
		server.Stop()
		_ = listener.Close()
		<-done
	})
	return NewClient(connection)
}

// TestOfficialServiceBoundary 验证公众号能力完整穿过 gRPC 编解码
func TestOfficialServiceBoundary(test *testing.T) {
	implementation := &officialImplementation{}
	client := connectOfficialService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if result, err := client.Follow(ctx, "official"); err != nil || result.GetUsername() != "official" {
		test.Fatalf("公众号关注结果未传递：%v %v", result, err)
	}
	if result, err := client.Quit(ctx, "official"); err != nil || result.GetCode() != 1 {
		test.Fatalf("公众号取消关注结果未传递：%v %v", result, err)
	}
	if result, err := client.MpGetA8Key(ctx, "https://example.test/a"); err != nil || result.GetA8Key() != "key" || implementation.url != "https://example.test/a" {
		test.Fatalf("公众号 A8Key 未传递：%v %v", result, err)
	}
	if result, err := client.JSAPIPreVerify(ctx, &officialtype.JSAPIPreVerifyParams{URL: "https://example.test/b"}); err != nil || result.GetAppNickname() != "app" || implementation.url != "https://example.test/b" {
		test.Fatalf("公众号 JSAPI 预验证未传递：%v %v", result, err)
	}
	if result, err := client.OauthAuthorize(ctx, &officialtype.OAuthParams{URL: "https://example.test/c"}); err != nil || result.GetRedirectURL() != "https://example.test/redirect" || implementation.url != "https://example.test/c" {
		test.Fatalf("公众号 OAuth 授权未传递：%v %v", result, err)
	}
	if result, err := client.ReadArticle(ctx, "https://example.test/read"); err != nil || result.GetResponseBody() != "read" || implementation.url != "https://example.test/read" {
		test.Fatalf("公众号文章阅读未传递：%v %v", result, err)
	}
	if result, err := client.LikeArticle(ctx, "https://example.test/like"); err != nil || result.GetResponseBody() != "like" || implementation.url != "https://example.test/like" {
		test.Fatalf("公众号文章点赞未传递：%v %v", result, err)
	}
	if len(implementation.calls) != 7 {
		test.Fatalf("公众号业务方法未全部调用：%v", implementation.calls)
	}
}

// TestOfficialClientContext 验证全部公众号入口拒绝空上下文和空参数
func TestOfficialClientContext(test *testing.T) {
	client := &Client{}
	operations := []func() error{
		func() error { _, err := client.Follow(nil, "official"); return err },
		func() error { _, err := client.Quit(nil, "official"); return err },
		func() error { _, err := client.MpGetA8Key(nil, "https://example.test"); return err },
		func() error { _, err := client.JSAPIPreVerify(nil, &officialtype.JSAPIPreVerifyParams{}); return err },
		func() error { _, err := client.OauthAuthorize(nil, &officialtype.OAuthParams{}); return err },
		func() error { _, err := client.ReadArticle(nil, "https://example.test"); return err },
		func() error { _, err := client.LikeArticle(nil, "https://example.test"); return err },
	}
	for _, call := range operations {
		if err := call(); err == nil {
			test.Fatal("公众号入口必须拒绝空上下文")
		}
	}
	for _, call := range []func() error{
		func() error { _, err := client.JSAPIPreVerify(context.Background(), nil); return err },
		func() error { _, err := client.OauthAuthorize(context.Background(), nil); return err },
	} {
		if err := call(); status.Code(err) != codes.InvalidArgument {
			test.Fatalf("空参数应返回 InvalidArgument：%v", err)
		}
	}
}

// TestOfficialMissingResult 验证下游空结果不会冒充成功
func TestOfficialMissingResult(test *testing.T) {
	client := connectOfficialService(test, &officialImplementation{missing: true})
	if _, err := client.Follow(context.Background(), "official"); status.Code(err) != codes.Internal {
		test.Fatalf("空关注结果应返回 Internal：%v", err)
	}
}
