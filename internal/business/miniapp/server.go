package miniapp

import (
	"context"

	miniappability "github.com/golemwx/sdk/business/miniapp"
	miniapprpc "github.com/golemwx/sdk/internal/rpc/miniapp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将小程序业务交给 frame
type server struct {
	miniapprpc.UnimplementedServiceServer                        // 服务基础实现
	implementation                        miniappability.Ability // frame 小程序实现
}

var _ miniapprpc.ServiceServer = (*server)(nil)

// Register 注册小程序业务服务
func Register(target *grpc.Server, implementation miniappability.Ability) {
	if implementation != nil {
		miniapprpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// JSLogin 获取小程序 JS 登录信息
func (server *server) JSLogin(ctx context.Context, request *miniapprpc.JSLoginRequest) (*miniapprpc.JSLoginResponse, error) {
	result, err := server.implementation.JSLogin(ctx, request.GetAppID())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序登录结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.JSLoginResponse{Result: result}, nil
}

// QrcodeAuthLogin 使用二维码授权小程序
func (server *server) QrcodeAuthLogin(ctx context.Context, request *miniapprpc.QrcodeAuthLoginRequest) (*miniapprpc.QrcodeAuthLoginResponse, error) {
	result, err := server.implementation.QrcodeAuthLogin(ctx, request.GetUUID())
	if err != nil {
		return nil, err
	}
	return &miniapprpc.QrcodeAuthLoginResponse{Result: result}, nil
}

// GetRuntimeSession 获取小程序运行时会话
func (server *server) GetRuntimeSession(ctx context.Context, request *miniapprpc.GetRuntimeSessionRequest) (*miniapprpc.GetRuntimeSessionResponse, error) {
	result, err := server.implementation.GetRuntimeSession(ctx, request.GetAppID())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序运行时会话不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.GetRuntimeSessionResponse{Result: result}, nil
}

// GetSessionQRCode 获取运行时支付二维码
func (server *server) GetSessionQRCode(ctx context.Context, request *miniapprpc.GetSessionQRCodeRequest) (*miniapprpc.GetSessionQRCodeResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "小程序支付二维码参数不能为空")
	}
	result, err := server.implementation.GetSessionQRCode(ctx, params)
	if err != nil {
		return nil, err
	}
	return &miniapprpc.GetSessionQRCodeResponse{Result: result}, nil
}

// OperateWxData 操作小程序数据
func (server *server) OperateWxData(ctx context.Context, request *miniapprpc.OperateWxDataRequest) (*miniapprpc.OperateWxDataResponse, error) {
	result, err := server.implementation.OperateWxData(ctx, request.GetAppID(), request.GetData(), request.GetOperate())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序数据操作结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.OperateWxDataResponse{Result: result}, nil
}

// CloudCallFunction 调用小程序云函数
func (server *server) CloudCallFunction(ctx context.Context, request *miniapprpc.CloudCallFunctionRequest) (*miniapprpc.CloudCallFunctionResponse, error) {
	result, err := server.implementation.CloudCallFunction(ctx, request.GetAppID(), request.GetData())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序云函数结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.CloudCallFunctionResponse{Result: result}, nil
}

// SendVerifyCode 发送手机号验证码
func (server *server) SendVerifyCode(ctx context.Context, request *miniapprpc.SendVerifyCodeRequest) (*miniapprpc.SendVerifyCodeResponse, error) {
	result, err := server.implementation.SendVerifyCode(ctx, request.GetAppID(), request.GetMobile(), request.GetOperate())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序验证码发送结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.SendVerifyCodeResponse{Result: result}, nil
}

// CheckVerifyCode 校验手机号验证码
func (server *server) CheckVerifyCode(ctx context.Context, request *miniapprpc.CheckVerifyCodeRequest) (*miniapprpc.CheckVerifyCodeResponse, error) {
	result, err := server.implementation.CheckVerifyCode(ctx, request.GetAppID(), request.GetMobile(), request.GetCode(), request.GetOperate())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序验证码校验结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.CheckVerifyCodeResponse{Result: result}, nil
}

// GetAllMobile 获取小程序可见手机号
func (server *server) GetAllMobile(ctx context.Context, request *miniapprpc.GetAllMobileRequest) (*miniapprpc.GetAllMobileResponse, error) {
	items, err := server.implementation.GetAllMobile(ctx, request.GetAppID())
	if err != nil {
		return nil, err
	}
	return &miniapprpc.GetAllMobileResponse{Items: items}, nil
}

// AddMobile 绑定小程序手机号
func (server *server) AddMobile(ctx context.Context, request *miniapprpc.AddMobileRequest) (*miniapprpc.AddMobileResponse, error) {
	result, err := server.implementation.AddMobile(ctx, request.GetAppID(), request.GetMobile(), request.GetCode())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序手机号绑定结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.AddMobileResponse{Result: result}, nil
}

// DelMobile 解绑小程序手机号
func (server *server) DelMobile(ctx context.Context, request *miniapprpc.DelMobileRequest) (*miniapprpc.DelMobileResponse, error) {
	return &miniapprpc.DelMobileResponse{}, server.implementation.DelMobile(ctx, request.GetAppID(), request.GetMobile())
}

// GetRandomAvatar 获取随机头像建议
func (server *server) GetRandomAvatar(ctx context.Context, request *miniapprpc.GetRandomAvatarRequest) (*miniapprpc.GetRandomAvatarResponse, error) {
	result, err := server.implementation.GetRandomAvatar(ctx, request.GetAppID())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序随机头像结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.GetRandomAvatarResponse{Result: result}, nil
}

// AddAvatar 添加小程序头像
func (server *server) AddAvatar(ctx context.Context, request *miniapprpc.AddAvatarRequest) (*miniapprpc.AddAvatarResponse, error) {
	return &miniapprpc.AddAvatarResponse{}, server.implementation.AddAvatar(ctx, request.GetAppID(), request.GetNickname(), request.GetFileKey())
}

// UploadAvatarImg 上传小程序头像图片
func (server *server) UploadAvatarImg(ctx context.Context, request *miniapprpc.UploadAvatarImgRequest) (*miniapprpc.UploadAvatarImgResponse, error) {
	result, err := server.implementation.UploadAvatarImg(ctx, request.GetAppID(), request.GetImage())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序头像上传结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.UploadAvatarImgResponse{Result: result}, nil
}

// GetRecord 获取小程序使用记录
func (server *server) GetRecord(ctx context.Context, request *miniapprpc.GetRecordRequest) (*miniapprpc.GetRecordResponse, error) {
	result, err := server.implementation.GetRecord(ctx)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序使用记录不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.GetRecordResponse{Result: result}, nil
}

// AddRecord 添加小程序使用记录
func (server *server) AddRecord(ctx context.Context, request *miniapprpc.AddRecordRequest) (*miniapprpc.AddRecordResponse, error) {
	return &miniapprpc.AddRecordResponse{}, server.implementation.AddRecord(ctx, request.GetUsername())
}

// GetUserOpenID 查询业务用户 OpenID
func (server *server) GetUserOpenID(ctx context.Context, request *miniapprpc.GetUserOpenIDRequest) (*miniapprpc.GetUserOpenIDResponse, error) {
	result, err := server.implementation.GetUserOpenID(ctx, request.GetAppID(), request.GetUsername())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序用户 OpenID 结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.GetUserOpenIDResponse{Result: result}, nil
}

// OauthSdkApp 确认第三方 SDK 授权
func (server *server) OauthSdkApp(ctx context.Context, request *miniapprpc.OauthSdkAppRequest) (*miniapprpc.OauthSdkAppResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "小程序 SDK 授权参数不能为空")
	}
	result, err := server.implementation.OauthSdkApp(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "小程序 SDK 授权结果不能为空")
	if err != nil {
		return nil, err
	}
	return &miniapprpc.OauthSdkAppResponse{Result: result}, nil
}

// ThirdAppGrant 发起第三方应用授权
func (server *server) ThirdAppGrant(ctx context.Context, request *miniapprpc.ThirdAppGrantRequest) (*miniapprpc.ThirdAppGrantResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "小程序第三方应用授权参数不能为空")
	}
	result, err := server.implementation.ThirdAppGrant(ctx, params)
	if err != nil {
		return nil, err
	}
	return &miniapprpc.ThirdAppGrantResponse{Result: result}, nil
}
