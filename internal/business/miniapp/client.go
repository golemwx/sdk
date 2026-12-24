// Package miniapp 包装小程序业务 RPC
package miniapp

import (
	"context"

	miniappability "github.com/golemwx/sdk/business/miniapp"
	"github.com/golemwx/sdk/internal/fault"
	miniapprpc "github.com/golemwx/sdk/internal/rpc/miniapp"
	miniapptype "github.com/golemwx/sdk/types/miniapp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开小程序能力
type Client struct {
	remote miniapprpc.ServiceClient // 生成的传输客户端
}

var _ miniappability.Ability = (*Client)(nil)

// NewClient 构造连接上的小程序能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: miniapprpc.NewServiceClient(connection)}
}

// JSLogin 获取小程序 JS 登录信息
func (client *Client) JSLogin(ctx context.Context, appID string) (*miniapptype.JSLoginResult, error) {
	if err := fault.Context(ctx, "miniapp.js_login"); err != nil {
		return nil, err
	}
	response, err := client.remote.JSLogin(ctx, &miniapprpc.JSLoginRequest{AppID: appID})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序登录结果不能为空")
}

// QrcodeAuthLogin 使用二维码授权小程序
func (client *Client) QrcodeAuthLogin(ctx context.Context, uuid string) (string, error) {
	if err := fault.Context(ctx, "miniapp.qrcode_auth_login"); err != nil {
		return "", err
	}
	response, err := client.remote.QrcodeAuthLogin(ctx, &miniapprpc.QrcodeAuthLoginRequest{UUID: uuid})
	if err != nil {
		return "", err
	}
	return response.GetResult(), nil
}

// GetRuntimeSession 获取小程序运行时会话
func (client *Client) GetRuntimeSession(ctx context.Context, appID string) (*miniapptype.RuntimeSession, error) {
	if err := fault.Context(ctx, "miniapp.get_runtime_session"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetRuntimeSession(ctx, &miniapprpc.GetRuntimeSessionRequest{AppID: appID})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序运行时会话不能为空")
}

// GetSessionQRCode 获取运行时支付二维码
func (client *Client) GetSessionQRCode(ctx context.Context, params *miniapptype.SessionQRCodeParams) (string, error) {
	if err := fault.Context(ctx, "miniapp.get_session_qrcode"); err != nil {
		return "", err
	}
	if params == nil {
		return "", status.Error(codes.InvalidArgument, "小程序支付二维码参数不能为空")
	}
	response, err := client.remote.GetSessionQRCode(ctx, &miniapprpc.GetSessionQRCodeRequest{Params: params})
	if err != nil {
		return "", err
	}
	return response.GetResult(), nil
}

// OperateWxData 操作小程序数据
func (client *Client) OperateWxData(ctx context.Context, appID string, data []byte, operate int32) (*miniapptype.JSOperateResult, error) {
	if err := fault.Context(ctx, "miniapp.operate_wx_data"); err != nil {
		return nil, err
	}
	response, err := client.remote.OperateWxData(ctx, &miniapprpc.OperateWxDataRequest{AppID: appID, Data: data, Operate: operate})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序数据操作结果不能为空")
}

// CloudCallFunction 调用小程序云函数
func (client *Client) CloudCallFunction(ctx context.Context, appID string, data []byte) (*miniapptype.JSOperateResult, error) {
	if err := fault.Context(ctx, "miniapp.cloud_call_function"); err != nil {
		return nil, err
	}
	response, err := client.remote.CloudCallFunction(ctx, &miniapprpc.CloudCallFunctionRequest{AppID: appID, Data: data})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序云函数结果不能为空")
}

// SendVerifyCode 发送手机号验证码
func (client *Client) SendVerifyCode(ctx context.Context, appID, mobile string, operate int32) (*miniapptype.VerifyCodeSent, error) {
	if err := fault.Context(ctx, "miniapp.send_verify_code"); err != nil {
		return nil, err
	}
	response, err := client.remote.SendVerifyCode(ctx, &miniapprpc.SendVerifyCodeRequest{AppID: appID, Mobile: mobile, Operate: operate})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序验证码发送结果不能为空")
}

// CheckVerifyCode 校验手机号验证码
func (client *Client) CheckVerifyCode(ctx context.Context, appID, mobile, code string, operate int32) (*miniapptype.VerifyCodeResult, error) {
	if err := fault.Context(ctx, "miniapp.check_verify_code"); err != nil {
		return nil, err
	}
	response, err := client.remote.CheckVerifyCode(ctx, &miniapprpc.CheckVerifyCodeRequest{AppID: appID, Mobile: mobile, Code: code, Operate: operate})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序验证码校验结果不能为空")
}

// GetAllMobile 获取小程序可见手机号
func (client *Client) GetAllMobile(ctx context.Context, appID string) ([]*miniapptype.PhoneItem, error) {
	if err := fault.Context(ctx, "miniapp.get_all_mobile"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetAllMobile(ctx, &miniapprpc.GetAllMobileRequest{AppID: appID})
	if err != nil {
		return nil, err
	}
	return response.GetItems(), nil
}

// AddMobile 绑定小程序手机号
func (client *Client) AddMobile(ctx context.Context, appID, mobile, code string) (*miniapptype.VerifyCodeResult, error) {
	if err := fault.Context(ctx, "miniapp.add_mobile"); err != nil {
		return nil, err
	}
	response, err := client.remote.AddMobile(ctx, &miniapprpc.AddMobileRequest{AppID: appID, Mobile: mobile, Code: code})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序手机号绑定结果不能为空")
}

// DelMobile 解绑小程序手机号
func (client *Client) DelMobile(ctx context.Context, appID, mobile string) error {
	if err := fault.Context(ctx, "miniapp.del_mobile"); err != nil {
		return err
	}
	_, err := client.remote.DelMobile(ctx, &miniapprpc.DelMobileRequest{AppID: appID, Mobile: mobile})
	return err
}

// GetRandomAvatar 获取随机头像建议
func (client *Client) GetRandomAvatar(ctx context.Context, appID string) (*miniapptype.RandomAvatar, error) {
	if err := fault.Context(ctx, "miniapp.get_random_avatar"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetRandomAvatar(ctx, &miniapprpc.GetRandomAvatarRequest{AppID: appID})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序随机头像结果不能为空")
}

// AddAvatar 添加小程序头像
func (client *Client) AddAvatar(ctx context.Context, appID, nickname, fileKey string) error {
	if err := fault.Context(ctx, "miniapp.add_avatar"); err != nil {
		return err
	}
	_, err := client.remote.AddAvatar(ctx, &miniapprpc.AddAvatarRequest{AppID: appID, Nickname: nickname, FileKey: fileKey})
	return err
}

// UploadAvatarImg 上传小程序头像图片
func (client *Client) UploadAvatarImg(ctx context.Context, appID string, image []byte) (*miniapptype.AvatarImageResult, error) {
	if err := fault.Context(ctx, "miniapp.upload_avatar_img"); err != nil {
		return nil, err
	}
	response, err := client.remote.UploadAvatarImg(ctx, &miniapprpc.UploadAvatarImgRequest{AppID: appID, Image: image})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序头像上传结果不能为空")
}

// GetRecord 获取小程序使用记录
func (client *Client) GetRecord(ctx context.Context) (*miniapptype.UsageRecord, error) {
	if err := fault.Context(ctx, "miniapp.get_record"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetRecord(ctx, &miniapprpc.GetRecordRequest{})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序使用记录不能为空")
}

// AddRecord 添加小程序使用记录
func (client *Client) AddRecord(ctx context.Context, username string) error {
	if err := fault.Context(ctx, "miniapp.add_record"); err != nil {
		return err
	}
	_, err := client.remote.AddRecord(ctx, &miniapprpc.AddRecordRequest{Username: username})
	return err
}

// GetUserOpenID 查询业务用户 OpenID
func (client *Client) GetUserOpenID(ctx context.Context, appID, username string) (*miniapptype.UserOpenID, error) {
	if err := fault.Context(ctx, "miniapp.get_user_openid"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetUserOpenID(ctx, &miniapprpc.GetUserOpenIDRequest{AppID: appID, Username: username})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序用户 OpenID 结果不能为空")
}

// OauthSdkApp 确认第三方 SDK 授权
func (client *Client) OauthSdkApp(ctx context.Context, params *miniapptype.OauthSdkAppParams) (*miniapptype.SDKAuthResult, error) {
	if err := fault.Context(ctx, "miniapp.oauth_sdk_app"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "小程序 SDK 授权参数不能为空")
	}
	response, err := client.remote.OauthSdkApp(ctx, &miniapprpc.OauthSdkAppRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "小程序 SDK 授权结果不能为空")
}

// ThirdAppGrant 发起第三方应用授权
func (client *Client) ThirdAppGrant(ctx context.Context, params *miniapptype.ThirdAppGrantParams) (string, error) {
	if err := fault.Context(ctx, "miniapp.third_app_grant"); err != nil {
		return "", err
	}
	if params == nil {
		return "", status.Error(codes.InvalidArgument, "小程序第三方应用授权参数不能为空")
	}
	response, err := client.remote.ThirdAppGrant(ctx, &miniapprpc.ThirdAppGrantRequest{Params: params})
	if err != nil {
		return "", err
	}
	return response.GetResult(), nil
}

// requireResult 检查下游返回的必选结果
func requireResult[T any](result *T, message string) (*T, error) {
	if result == nil {
		return nil, status.Error(codes.Internal, message)
	}
	return result, nil
}
