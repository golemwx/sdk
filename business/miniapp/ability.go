// Package miniapp 声明小程序登录、数据、手机号、头像和授权能力
package miniapp

import (
	"context"

	miniapptype "github.com/golemwx/sdk/types/miniapp"
)

// Ability 小程序能力接口
type Ability interface {
	// JSLogin 获取小程序 JS 登录信息
	JSLogin(ctx context.Context, appID string) (*miniapptype.JSLoginResult, error)
	// QrcodeAuthLogin 使用二维码授权小程序
	QrcodeAuthLogin(ctx context.Context, uuid string) (string, error)
	// GetRuntimeSession 获取小程序运行时会话
	GetRuntimeSession(ctx context.Context, appID string) (*miniapptype.RuntimeSession, error)
	// GetSessionQRCode 获取运行时支付二维码
	GetSessionQRCode(ctx context.Context, params *miniapptype.SessionQRCodeParams) (string, error)
	// OperateWxData 操作小程序数据
	OperateWxData(ctx context.Context, appID string, data []byte, operate int32) (*miniapptype.JSOperateResult, error)
	// CloudCallFunction 调用小程序云函数
	CloudCallFunction(ctx context.Context, appID string, data []byte) (*miniapptype.JSOperateResult, error)
	// SendVerifyCode 发送手机号验证码
	SendVerifyCode(ctx context.Context, appID, mobile string, operate int32) (*miniapptype.VerifyCodeSent, error)
	// CheckVerifyCode 校验手机号验证码
	CheckVerifyCode(ctx context.Context, appID, mobile, code string, operate int32) (*miniapptype.VerifyCodeResult, error)
	// GetAllMobile 获取小程序可见手机号
	GetAllMobile(ctx context.Context, appID string) ([]*miniapptype.PhoneItem, error)
	// AddMobile 绑定小程序手机号
	AddMobile(ctx context.Context, appID, mobile, code string) (*miniapptype.VerifyCodeResult, error)
	// DelMobile 解绑小程序手机号
	DelMobile(ctx context.Context, appID, mobile string) error
	// GetRandomAvatar 获取随机头像建议
	GetRandomAvatar(ctx context.Context, appID string) (*miniapptype.RandomAvatar, error)
	// AddAvatar 添加小程序头像
	AddAvatar(ctx context.Context, appID, nickname, fileKey string) error
	// UploadAvatarImg 上传不超过 Core 限制的小程序头像图片
	UploadAvatarImg(ctx context.Context, appID string, image []byte) (*miniapptype.AvatarImageResult, error)
	// GetRecord 获取小程序使用记录
	GetRecord(ctx context.Context) (*miniapptype.UsageRecord, error)
	// AddRecord 添加小程序使用记录
	AddRecord(ctx context.Context, username string) error
	// GetUserOpenID 查询业务用户 OpenID
	GetUserOpenID(ctx context.Context, appID, username string) (*miniapptype.UserOpenID, error)
	// OauthSdkApp 确认第三方 SDK 授权
	OauthSdkApp(ctx context.Context, params *miniapptype.OauthSdkAppParams) (*miniapptype.SDKAuthResult, error)
	// ThirdAppGrant 发起第三方应用授权
	ThirdAppGrant(ctx context.Context, params *miniapptype.ThirdAppGrantParams) (string, error)
}
