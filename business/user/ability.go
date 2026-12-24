// Package user 声明当前账号资料、安全和运动能力
package user

import (
	"context"

	usertype "github.com/golemwx/sdk/types/user"
)

// Ability 当前账号能力接口
type Ability interface {
	// GetProfile 查询当前账号资料
	GetProfile(ctx context.Context) (*usertype.ProfileResult, error)
	// UpdateProfile 更新当前账号资料
	UpdateProfile(ctx context.Context, params *usertype.UpdateProfileParams) (*usertype.OperateResult, error)
	// UploadAvatar 上传不超过 Core 限制的当前账号头像
	UploadAvatar(ctx context.Context, image []byte) (*usertype.UploadAvatarResult, error)
	// GetQRCode 获取当前账号二维码
	GetQRCode(ctx context.Context, style uint32) (*usertype.QRCodeResult, error)
	// SetPrivacy 设置当前账号隐私项
	SetPrivacy(ctx context.Context, function, value int32) (*usertype.OperateResult, error)
	// SetAlias 设置当前账号微信号
	SetAlias(ctx context.Context, alias string) (*usertype.SetResult, error)
	// GetSafetyInfo 查询安全设备信息
	GetSafetyInfo(ctx context.Context) (*usertype.SafetyInfoResult, error)
	// DelSafeDevice 删除安全设备
	DelSafeDevice(ctx context.Context, uuid string) (*usertype.DeleteSafeDeviceResult, error)
	// ReportMotion 上报运动步数
	ReportMotion(ctx context.Context, deviceID, deviceType string, stepCount int64) (*usertype.MotionResult, error)
}
