package user

import (
	"context"

	userability "github.com/golemwx/sdk/business/user"
	userrpc "github.com/golemwx/sdk/internal/rpc/user"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将当前账号业务交给 frame
type server struct {
	userrpc.UnimplementedServiceServer                     // 服务基础实现
	implementation                     userability.Ability // frame 当前账号实现
}

var _ userrpc.ServiceServer = (*server)(nil)

// Register 注册当前账号业务服务
func Register(target *grpc.Server, implementation userability.Ability) {
	if implementation != nil {
		userrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// GetProfile 查询当前账号资料
func (server *server) GetProfile(ctx context.Context, request *userrpc.GetProfileRequest) (*userrpc.GetProfileResponse, error) {
	result, err := server.implementation.GetProfile(ctx)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号资料结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.GetProfileResponse{Result: result}, nil
}

// UpdateProfile 更新当前账号资料
func (server *server) UpdateProfile(ctx context.Context, request *userrpc.UpdateProfileRequest) (*userrpc.UpdateProfileResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "当前账号资料修改参数不能为空")
	}
	result, err := server.implementation.UpdateProfile(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号资料修改结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.UpdateProfileResponse{Result: result}, nil
}

// UploadAvatar 上传当前账号头像
func (server *server) UploadAvatar(ctx context.Context, request *userrpc.UploadAvatarRequest) (*userrpc.UploadAvatarResponse, error) {
	result, err := server.implementation.UploadAvatar(ctx, request.GetImage())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号头像上传结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.UploadAvatarResponse{Result: result}, nil
}

// GetQRCode 获取当前账号二维码
func (server *server) GetQRCode(ctx context.Context, request *userrpc.GetQRCodeRequest) (*userrpc.GetQRCodeResponse, error) {
	result, err := server.implementation.GetQRCode(ctx, request.GetStyle())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号二维码结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.GetQRCodeResponse{Result: result}, nil
}

// SetPrivacy 设置当前账号隐私项
func (server *server) SetPrivacy(ctx context.Context, request *userrpc.SetPrivacyRequest) (*userrpc.SetPrivacyResponse, error) {
	result, err := server.implementation.SetPrivacy(ctx, request.GetFunction(), request.GetValue())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号隐私设置结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.SetPrivacyResponse{Result: result}, nil
}

// SetAlias 设置当前账号微信号
func (server *server) SetAlias(ctx context.Context, request *userrpc.SetAliasRequest) (*userrpc.SetAliasResponse, error) {
	result, err := server.implementation.SetAlias(ctx, request.GetAlias())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号微信号设置结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.SetAliasResponse{Result: result}, nil
}

// GetSafetyInfo 查询安全设备信息
func (server *server) GetSafetyInfo(ctx context.Context, request *userrpc.GetSafetyInfoRequest) (*userrpc.GetSafetyInfoResponse, error) {
	result, err := server.implementation.GetSafetyInfo(ctx)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "当前账号安全信息结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.GetSafetyInfoResponse{Result: result}, nil
}

// DelSafeDevice 删除安全设备
func (server *server) DelSafeDevice(ctx context.Context, request *userrpc.DelSafeDeviceRequest) (*userrpc.DelSafeDeviceResponse, error) {
	result, err := server.implementation.DelSafeDevice(ctx, request.GetUUID())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "安全设备删除结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.DelSafeDeviceResponse{Result: result}, nil
}

// ReportMotion 上报运动步数
func (server *server) ReportMotion(ctx context.Context, request *userrpc.ReportMotionRequest) (*userrpc.ReportMotionResponse, error) {
	result, err := server.implementation.ReportMotion(ctx, request.GetDeviceID(), request.GetDeviceType(), request.GetStepCount())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "运动步数上报结果不能为空")
	if err != nil {
		return nil, err
	}
	return &userrpc.ReportMotionResponse{Result: result}, nil
}
