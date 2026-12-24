package miniapp

import (
	"context"
	"net"
	"testing"
	"time"

	miniappability "github.com/golemwx/sdk/business/miniapp"
	"github.com/golemwx/sdk/internal/transport"
	miniapptype "github.com/golemwx/sdk/types/miniapp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// miniappImplementation 记录小程序 RPC 参数并返回公开结果
type miniappImplementation struct {
	calls   []string // 收到的业务调用
	appID   string   // 收到的小程序标识
	image   []byte   // 收到的头像数据
	missing bool     // 返回空登录结果
}

// JSLogin 返回小程序登录结果
func (implementation *miniappImplementation) JSLogin(ctx context.Context, appID string) (*miniapptype.JSLoginResult, error) {
	implementation.calls = append(implementation.calls, "JSLogin")
	implementation.appID = appID
	if implementation.missing {
		return nil, nil
	}
	return &miniapptype.JSLoginResult{OpenID: "openid", Code: "code"}, nil
}

// QrcodeAuthLogin 返回二维码授权结果
func (implementation *miniappImplementation) QrcodeAuthLogin(ctx context.Context, uuid string) (string, error) {
	implementation.calls = append(implementation.calls, "QrcodeAuthLogin")
	return "authorized", nil
}

// GetRuntimeSession 返回运行时会话
func (implementation *miniappImplementation) GetRuntimeSession(ctx context.Context, appID string) (*miniapptype.RuntimeSession, error) {
	implementation.calls = append(implementation.calls, "GetRuntimeSession")
	return &miniapptype.RuntimeSession{SessionID: "session"}, nil
}

// GetSessionQRCode 返回运行时支付二维码
func (implementation *miniappImplementation) GetSessionQRCode(ctx context.Context, params *miniapptype.SessionQRCodeParams) (string, error) {
	implementation.calls = append(implementation.calls, "GetSessionQRCode")
	return "qrcode", nil
}

// OperateWxData 返回数据操作结果
func (implementation *miniappImplementation) OperateWxData(ctx context.Context, appID string, data []byte, operate int32) (*miniapptype.JSOperateResult, error) {
	implementation.calls = append(implementation.calls, "OperateWxData")
	return &miniapptype.JSOperateResult{Data: data}, nil
}

// CloudCallFunction 返回云函数调用结果
func (implementation *miniappImplementation) CloudCallFunction(ctx context.Context, appID string, data []byte) (*miniapptype.JSOperateResult, error) {
	implementation.calls = append(implementation.calls, "CloudCallFunction")
	return &miniapptype.JSOperateResult{Data: data}, nil
}

// SendVerifyCode 返回验证码发送结果
func (implementation *miniappImplementation) SendVerifyCode(ctx context.Context, appID, mobile string, operate int32) (*miniapptype.VerifyCodeSent, error) {
	implementation.calls = append(implementation.calls, "SendVerifyCode")
	return &miniapptype.VerifyCodeSent{Status: 1}, nil
}

// CheckVerifyCode 返回验证码校验结果
func (implementation *miniappImplementation) CheckVerifyCode(ctx context.Context, appID, mobile, code string, operate int32) (*miniapptype.VerifyCodeResult, error) {
	implementation.calls = append(implementation.calls, "CheckVerifyCode")
	return &miniapptype.VerifyCodeResult{Status: 1}, nil
}

// GetAllMobile 返回手机号列表
func (implementation *miniappImplementation) GetAllMobile(ctx context.Context, appID string) ([]*miniapptype.PhoneItem, error) {
	implementation.calls = append(implementation.calls, "GetAllMobile")
	return []*miniapptype.PhoneItem{{Mobile: "13800000000"}}, nil
}

// AddMobile 返回绑定结果
func (implementation *miniappImplementation) AddMobile(ctx context.Context, appID, mobile, code string) (*miniapptype.VerifyCodeResult, error) {
	implementation.calls = append(implementation.calls, "AddMobile")
	return &miniapptype.VerifyCodeResult{Status: 1}, nil
}

// DelMobile 解绑手机号
func (implementation *miniappImplementation) DelMobile(ctx context.Context, appID, mobile string) error {
	implementation.calls = append(implementation.calls, "DelMobile")
	return nil
}

// GetRandomAvatar 返回随机头像
func (implementation *miniappImplementation) GetRandomAvatar(ctx context.Context, appID string) (*miniapptype.RandomAvatar, error) {
	implementation.calls = append(implementation.calls, "GetRandomAvatar")
	return &miniapptype.RandomAvatar{Nickname: "nickname"}, nil
}

// AddAvatar 添加头像
func (implementation *miniappImplementation) AddAvatar(ctx context.Context, appID, nickname, fileKey string) error {
	implementation.calls = append(implementation.calls, "AddAvatar")
	return nil
}

// UploadAvatarImg 返回头像上传结果
func (implementation *miniappImplementation) UploadAvatarImg(ctx context.Context, appID string, image []byte) (*miniapptype.AvatarImageResult, error) {
	implementation.calls = append(implementation.calls, "UploadAvatarImg")
	implementation.image = image
	return &miniapptype.AvatarImageResult{FileKey: "file"}, nil
}

// GetRecord 返回使用记录
func (implementation *miniappImplementation) GetRecord(ctx context.Context) (*miniapptype.UsageRecord, error) {
	implementation.calls = append(implementation.calls, "GetRecord")
	return &miniapptype.UsageRecord{Status: 1}, nil
}

// AddRecord 添加使用记录
func (implementation *miniappImplementation) AddRecord(ctx context.Context, username string) error {
	implementation.calls = append(implementation.calls, "AddRecord")
	return nil
}

// GetUserOpenID 返回用户 OpenID
func (implementation *miniappImplementation) GetUserOpenID(ctx context.Context, appID, username string) (*miniapptype.UserOpenID, error) {
	implementation.calls = append(implementation.calls, "GetUserOpenID")
	return &miniapptype.UserOpenID{OpenID: "openid"}, nil
}

// OauthSdkApp 返回 SDK 授权结果
func (implementation *miniappImplementation) OauthSdkApp(ctx context.Context, params *miniapptype.OauthSdkAppParams) (*miniapptype.SDKAuthResult, error) {
	implementation.calls = append(implementation.calls, "OauthSdkApp")
	return &miniapptype.SDKAuthResult{Token: "token"}, nil
}

// ThirdAppGrant 返回第三方应用授权地址
func (implementation *miniappImplementation) ThirdAppGrant(ctx context.Context, params *miniapptype.ThirdAppGrantParams) (string, error) {
	implementation.calls = append(implementation.calls, "ThirdAppGrant")
	return "https://example.test/grant", nil
}

// connectMiniappService 建立经过真实编解码和错误拦截器的内存连接
func connectMiniappService(test *testing.T, implementation miniappability.Ability) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///miniapp-test",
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

// TestMiniappServiceBoundary 验证小程序能力完整穿过 gRPC 编解码
func TestMiniappServiceBoundary(test *testing.T) {
	implementation := &miniappImplementation{}
	client := connectMiniappService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	login, err := client.JSLogin(ctx, "app")
	if err != nil || login.GetOpenID() != "openid" || implementation.appID != "app" {
		test.Fatalf("小程序登录结果或参数未传递：%v %v", login, err)
	}
	if result, err := client.QrcodeAuthLogin(ctx, "uuid"); err != nil || result != "authorized" {
		test.Fatalf("小程序二维码授权结果未传递：%q %v", result, err)
	}
	if result, err := client.GetRuntimeSession(ctx, "app"); err != nil || result.GetSessionID() != "session" {
		test.Fatalf("小程序运行时会话未传递：%v %v", result, err)
	}
	if result, err := client.GetSessionQRCode(ctx, &miniapptype.SessionQRCodeParams{AppID: "app"}); err != nil || result != "qrcode" {
		test.Fatalf("小程序支付二维码未传递：%q %v", result, err)
	}
	if result, err := client.OperateWxData(ctx, "app", []byte("data"), 2); err != nil || string(result.GetData()) != "data" {
		test.Fatalf("小程序数据操作未传递：%v %v", result, err)
	}
	if result, err := client.CloudCallFunction(ctx, "app", []byte("call")); err != nil || string(result.GetData()) != "call" {
		test.Fatalf("小程序云函数未传递：%v %v", result, err)
	}
	if result, err := client.SendVerifyCode(ctx, "app", "13800000000", 1); err != nil || result.GetStatus() != 1 {
		test.Fatalf("小程序验证码发送未传递：%v %v", result, err)
	}
	if result, err := client.CheckVerifyCode(ctx, "app", "13800000000", "1234", 1); err != nil || result.GetStatus() != 1 {
		test.Fatalf("小程序验证码校验未传递：%v %v", result, err)
	}
	if result, err := client.GetAllMobile(ctx, "app"); err != nil || len(result) != 1 {
		test.Fatalf("小程序手机号列表未传递：%v %v", result, err)
	}
	if result, err := client.AddMobile(ctx, "app", "13800000000", "1234"); err != nil || result.GetStatus() != 1 {
		test.Fatalf("小程序手机号绑定未传递：%v %v", result, err)
	}
	if err := client.DelMobile(ctx, "app", "13800000000"); err != nil {
		test.Fatalf("小程序手机号解绑未传递：%v", err)
	}
	if result, err := client.GetRandomAvatar(ctx, "app"); err != nil || result.GetNickname() != "nickname" {
		test.Fatalf("小程序随机头像未传递：%v %v", result, err)
	}
	if err := client.AddAvatar(ctx, "app", "nickname", "file"); err != nil {
		test.Fatalf("小程序添加头像未传递：%v", err)
	}
	if result, err := client.UploadAvatarImg(ctx, "app", []byte("image")); err != nil || result.GetFileKey() != "file" || string(implementation.image) != "image" {
		test.Fatalf("小程序头像上传未传递：%v %v", result, err)
	}
	if result, err := client.GetRecord(ctx); err != nil || result.GetStatus() != 1 {
		test.Fatalf("小程序使用记录未传递：%v %v", result, err)
	}
	if err := client.AddRecord(ctx, "miniapp"); err != nil {
		test.Fatalf("小程序添加使用记录未传递：%v", err)
	}
	if result, err := client.GetUserOpenID(ctx, "app", "alice"); err != nil || result.GetOpenID() != "openid" {
		test.Fatalf("小程序用户 OpenID 未传递：%v %v", result, err)
	}
	if result, err := client.OauthSdkApp(ctx, &miniapptype.OauthSdkAppParams{AppID: "app"}); err != nil || result.GetToken() != "token" {
		test.Fatalf("小程序 SDK 授权未传递：%v %v", result, err)
	}
	if result, err := client.ThirdAppGrant(ctx, &miniapptype.ThirdAppGrantParams{AppID: "app"}); err != nil || result != "https://example.test/grant" {
		test.Fatalf("小程序第三方应用授权未传递：%q %v", result, err)
	}
	if len(implementation.calls) != 19 {
		test.Fatalf("小程序业务方法未全部调用：%v", implementation.calls)
	}
}

// TestMiniappClientContext 验证全部小程序入口拒绝空上下文和空参数
func TestMiniappClientContext(test *testing.T) {
	client := &Client{}
	operations := []struct {
		name string       // 操作名称
		call func() error // 发起调用
	}{
		{name: "JSLogin", call: func() error { _, err := client.JSLogin(nil, "app"); return err }},
		{name: "QrcodeAuthLogin", call: func() error { _, err := client.QrcodeAuthLogin(nil, "uuid"); return err }},
		{name: "GetRuntimeSession", call: func() error { _, err := client.GetRuntimeSession(nil, "app"); return err }},
		{name: "GetSessionQRCode", call: func() error { _, err := client.GetSessionQRCode(nil, &miniapptype.SessionQRCodeParams{}); return err }},
		{name: "OperateWxData", call: func() error { _, err := client.OperateWxData(nil, "app", nil, 0); return err }},
		{name: "CloudCallFunction", call: func() error { _, err := client.CloudCallFunction(nil, "app", nil); return err }},
		{name: "SendVerifyCode", call: func() error { _, err := client.SendVerifyCode(nil, "app", "", 0); return err }},
		{name: "CheckVerifyCode", call: func() error { _, err := client.CheckVerifyCode(nil, "app", "", "", 0); return err }},
		{name: "GetAllMobile", call: func() error { _, err := client.GetAllMobile(nil, "app"); return err }},
		{name: "AddMobile", call: func() error { _, err := client.AddMobile(nil, "app", "", ""); return err }},
		{name: "DelMobile", call: func() error { return client.DelMobile(nil, "app", "") }},
		{name: "GetRandomAvatar", call: func() error { _, err := client.GetRandomAvatar(nil, "app"); return err }},
		{name: "AddAvatar", call: func() error { return client.AddAvatar(nil, "app", "", "") }},
		{name: "UploadAvatarImg", call: func() error { _, err := client.UploadAvatarImg(nil, "app", nil); return err }},
		{name: "GetRecord", call: func() error { _, err := client.GetRecord(nil); return err }},
		{name: "AddRecord", call: func() error { return client.AddRecord(nil, "") }},
		{name: "GetUserOpenID", call: func() error { _, err := client.GetUserOpenID(nil, "app", ""); return err }},
		{name: "OauthSdkApp", call: func() error { _, err := client.OauthSdkApp(nil, &miniapptype.OauthSdkAppParams{}); return err }},
		{name: "ThirdAppGrant", call: func() error { _, err := client.ThirdAppGrant(nil, &miniapptype.ThirdAppGrantParams{}); return err }},
	}
	for _, operation := range operations {
		if err := operation.call(); err == nil {
			test.Errorf("%s 必须拒绝空上下文", operation.name)
		}
	}
	for _, call := range []func() error{
		func() error {
			_, err := client.GetSessionQRCode(context.Background(), nil)
			return err
		},
		func() error {
			_, err := client.OauthSdkApp(context.Background(), nil)
			return err
		},
		func() error {
			_, err := client.ThirdAppGrant(context.Background(), nil)
			return err
		},
	} {
		if err := call(); status.Code(err) != codes.InvalidArgument {
			test.Fatalf("空参数应返回 InvalidArgument：%v", err)
		}
	}
}

// TestMiniappMissingResult 验证下游空结果不会冒充成功
func TestMiniappMissingResult(test *testing.T) {
	implementation := &miniappImplementation{missing: true}
	client := connectMiniappService(test, implementation)
	if _, err := client.JSLogin(context.Background(), "app"); status.Code(err) != codes.Internal {
		test.Fatalf("空登录结果应返回 Internal：%v", err)
	}
}
