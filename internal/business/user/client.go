// Package user 包装当前账号业务 RPC
package user

import (
	"context"

	userability "github.com/golemwx/sdk/business/user"
	"github.com/golemwx/sdk/internal/fault"
	userrpc "github.com/golemwx/sdk/internal/rpc/user"
	usertype "github.com/golemwx/sdk/types/user"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开当前账号能力
type Client struct {
	remote userrpc.ServiceClient // 生成的传输客户端
}

var _ userability.Ability = (*Client)(nil)

// NewClient 构造连接上的当前账号能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: userrpc.NewServiceClient(connection)}
}

// GetProfile 查询当前账号资料
func (client *Client) GetProfile(ctx context.Context) (*usertype.ProfileResult, error) {
	if err := fault.Context(ctx, "user.get_profile"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetProfile(ctx, &userrpc.GetProfileRequest{})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号资料结果不能为空")
}

// UpdateProfile 更新当前账号资料
func (client *Client) UpdateProfile(ctx context.Context, params *usertype.UpdateProfileParams) (*usertype.OperateResult, error) {
	if err := fault.Context(ctx, "user.update_profile"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "当前账号资料修改参数不能为空")
	}
	response, err := client.remote.UpdateProfile(ctx, &userrpc.UpdateProfileRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号资料修改结果不能为空")
}

// UploadAvatar 上传当前账号头像
func (client *Client) UploadAvatar(ctx context.Context, image []byte) (*usertype.UploadAvatarResult, error) {
	if err := fault.Context(ctx, "user.upload_avatar"); err != nil {
		return nil, err
	}
	response, err := client.remote.UploadAvatar(ctx, &userrpc.UploadAvatarRequest{Image: image})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号头像上传结果不能为空")
}

// GetQRCode 获取当前账号二维码
func (client *Client) GetQRCode(ctx context.Context, style uint32) (*usertype.QRCodeResult, error) {
	if err := fault.Context(ctx, "user.get_qrcode"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetQRCode(ctx, &userrpc.GetQRCodeRequest{Style: style})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号二维码结果不能为空")
}

// SetPrivacy 设置当前账号隐私项
func (client *Client) SetPrivacy(ctx context.Context, function, value int32) (*usertype.OperateResult, error) {
	if err := fault.Context(ctx, "user.set_privacy"); err != nil {
		return nil, err
	}
	response, err := client.remote.SetPrivacy(ctx, &userrpc.SetPrivacyRequest{Function: function, Value: value})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号隐私设置结果不能为空")
}

// SetAlias 设置当前账号微信号
func (client *Client) SetAlias(ctx context.Context, alias string) (*usertype.SetResult, error) {
	if err := fault.Context(ctx, "user.set_alias"); err != nil {
		return nil, err
	}
	response, err := client.remote.SetAlias(ctx, &userrpc.SetAliasRequest{Alias: alias})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号微信号设置结果不能为空")
}

// GetSafetyInfo 查询安全设备信息
func (client *Client) GetSafetyInfo(ctx context.Context) (*usertype.SafetyInfoResult, error) {
	if err := fault.Context(ctx, "user.get_safety_info"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetSafetyInfo(ctx, &userrpc.GetSafetyInfoRequest{})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "当前账号安全信息结果不能为空")
}

// DelSafeDevice 删除安全设备
func (client *Client) DelSafeDevice(ctx context.Context, uuid string) (*usertype.DeleteSafeDeviceResult, error) {
	if err := fault.Context(ctx, "user.del_safe_device"); err != nil {
		return nil, err
	}
	response, err := client.remote.DelSafeDevice(ctx, &userrpc.DelSafeDeviceRequest{UUID: uuid})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "安全设备删除结果不能为空")
}

// ReportMotion 上报运动步数
func (client *Client) ReportMotion(ctx context.Context, deviceID, deviceType string, stepCount int64) (*usertype.MotionResult, error) {
	if err := fault.Context(ctx, "user.report_motion"); err != nil {
		return nil, err
	}
	response, err := client.remote.ReportMotion(ctx, &userrpc.ReportMotionRequest{DeviceID: deviceID, DeviceType: deviceType, StepCount: stepCount})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "运动步数上报结果不能为空")
}

// requireResult 检查下游返回的必选结果
func requireResult[T any](result *T, message string) (*T, error) {
	if result == nil {
		return nil, status.Error(codes.Internal, message)
	}
	return result, nil
}
