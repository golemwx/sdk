package payment

import (
	"context"

	paymentability "github.com/golemwx/sdk/business/payment"
	paymentrpc "github.com/golemwx/sdk/internal/rpc/payment"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将支付业务交给 frame
type server struct {
	paymentrpc.UnimplementedServiceServer                        // 服务基础实现
	implementation                        paymentability.Ability // frame 支付实现
}

var _ paymentrpc.ServiceServer = (*server)(nil)

// Register 注册支付业务服务
func Register(target *grpc.Server, implementation paymentability.Ability) {
	if implementation != nil {
		paymentrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// GetBankCardList 获取银行卡列表
func (server *server) GetBankCardList(ctx context.Context, request *paymentrpc.GetBankCardListRequest) (*paymentrpc.GetBankCardListResponse, error) {
	result, err := server.implementation.GetBankCardList(ctx)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "银行卡列表结果不能为空")
	if err != nil {
		return nil, err
	}
	return &paymentrpc.GetBankCardListResponse{Result: result}, nil
}

// GeneratePayQCode 生成收款二维码
func (server *server) GeneratePayQCode(ctx context.Context, request *paymentrpc.GeneratePayQCodeRequest) (*paymentrpc.GeneratePayQCodeResponse, error) {
	result, err := server.implementation.GeneratePayQCode(ctx)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "收款二维码结果不能为空")
	if err != nil {
		return nil, err
	}
	return &paymentrpc.GeneratePayQCodeResponse{Result: result}, nil
}

// CollectMoney 发起收款
func (server *server) CollectMoney(ctx context.Context, request *paymentrpc.CollectMoneyRequest) (*paymentrpc.CollectMoneyResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "收款参数不能为空")
	}
	result, err := server.implementation.CollectMoney(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "收款结果不能为空")
	if err != nil {
		return nil, err
	}
	return &paymentrpc.CollectMoneyResponse{Result: result}, nil
}

// QueryHongBaoDetail 查询红包详情
func (server *server) QueryHongBaoDetail(ctx context.Context, request *paymentrpc.QueryHongBaoDetailRequest) (*paymentrpc.QueryHongBaoDetailResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "红包详情查询参数不能为空")
	}
	result, err := server.implementation.QueryHongBaoDetail(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "红包详情结果不能为空")
	if err != nil {
		return nil, err
	}
	return &paymentrpc.QueryHongBaoDetailResponse{Result: result}, nil
}

// QueryHongBaoList 查询红包记录列表
func (server *server) QueryHongBaoList(ctx context.Context, request *paymentrpc.QueryHongBaoListRequest) (*paymentrpc.QueryHongBaoListResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "红包列表查询参数不能为空")
	}
	result, err := server.implementation.QueryHongBaoList(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "红包列表结果不能为空")
	if err != nil {
		return nil, err
	}
	return &paymentrpc.QueryHongBaoListResponse{Result: result}, nil
}

// GrabHongBao 领取红包
func (server *server) GrabHongBao(ctx context.Context, request *paymentrpc.GrabHongBaoRequest) (*paymentrpc.GrabHongBaoResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "领取红包参数不能为空")
	}
	result, err := server.implementation.GrabHongBao(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "领取红包结果不能为空")
	if err != nil {
		return nil, err
	}
	return &paymentrpc.GrabHongBaoResponse{Result: result}, nil
}
