// Package payment 包装支付业务 RPC
package payment

import (
	"context"

	paymentability "github.com/golemwx/sdk/business/payment"
	"github.com/golemwx/sdk/internal/fault"
	paymentrpc "github.com/golemwx/sdk/internal/rpc/payment"
	paymenttype "github.com/golemwx/sdk/types/payment"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开支付能力
type Client struct {
	remote paymentrpc.ServiceClient // 生成的传输客户端
}

var _ paymentability.Ability = (*Client)(nil)

// NewClient 构造连接上的支付能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: paymentrpc.NewServiceClient(connection)}
}

// GetBankCardList 获取银行卡列表
func (client *Client) GetBankCardList(ctx context.Context) (*paymenttype.TenPayResult, error) {
	if err := fault.Context(ctx, "payment.get_bank_card_list"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetBankCardList(ctx, &paymentrpc.GetBankCardListRequest{})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "银行卡列表结果不能为空")
}

// GeneratePayQCode 生成收款二维码
func (client *Client) GeneratePayQCode(ctx context.Context) (*paymenttype.QRCodeResult, error) {
	if err := fault.Context(ctx, "payment.generate_pay_qrcode"); err != nil {
		return nil, err
	}
	response, err := client.remote.GeneratePayQCode(ctx, &paymentrpc.GeneratePayQCodeRequest{})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "收款二维码结果不能为空")
}

// CollectMoney 发起收款
func (client *Client) CollectMoney(ctx context.Context, params *paymenttype.CollectMoneyParams) (*paymenttype.TenPayResult, error) {
	if err := fault.Context(ctx, "payment.collect_money"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "收款参数不能为空")
	}
	response, err := client.remote.CollectMoney(ctx, &paymentrpc.CollectMoneyRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "收款结果不能为空")
}

// QueryHongBaoDetail 查询红包详情
func (client *Client) QueryHongBaoDetail(ctx context.Context, params *paymenttype.QueryHongBaoDetailParams) (*paymenttype.HongBaoResult, error) {
	if err := fault.Context(ctx, "payment.query_hongbao_detail"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "红包详情查询参数不能为空")
	}
	response, err := client.remote.QueryHongBaoDetail(ctx, &paymentrpc.QueryHongBaoDetailRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "红包详情结果不能为空")
}

// QueryHongBaoList 查询红包记录列表
func (client *Client) QueryHongBaoList(ctx context.Context, params *paymenttype.QueryHongBaoListParams) (*paymenttype.HongBaoResult, error) {
	if err := fault.Context(ctx, "payment.query_hongbao_list"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "红包列表查询参数不能为空")
	}
	response, err := client.remote.QueryHongBaoList(ctx, &paymentrpc.QueryHongBaoListRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "红包列表结果不能为空")
}

// GrabHongBao 领取红包
func (client *Client) GrabHongBao(ctx context.Context, params *paymenttype.GrabHongBaoParams) (*paymenttype.HongBaoResult, error) {
	if err := fault.Context(ctx, "payment.grab_hongbao"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "领取红包参数不能为空")
	}
	response, err := client.remote.GrabHongBao(ctx, &paymentrpc.GrabHongBaoRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "领取红包结果不能为空")
}

// requireResult 检查下游返回的必选结果
func requireResult[T any](result *T, message string) (*T, error) {
	if result == nil {
		return nil, status.Error(codes.Internal, message)
	}
	return result, nil
}
