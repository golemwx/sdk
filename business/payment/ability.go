// Package payment 声明银行卡、收款和红包能力
package payment

import (
	"context"

	paymenttype "github.com/golemwx/sdk/types/payment"
)

// Ability 支付能力接口
type Ability interface {
	// GetBankCardList 获取银行卡列表
	GetBankCardList(ctx context.Context) (*paymenttype.TenPayResult, error)
	// GeneratePayQCode 生成收款二维码
	GeneratePayQCode(ctx context.Context) (*paymenttype.QRCodeResult, error)
	// CollectMoney 发起收款
	CollectMoney(ctx context.Context, params *paymenttype.CollectMoneyParams) (*paymenttype.TenPayResult, error)
	// QueryHongBaoDetail 查询红包详情
	QueryHongBaoDetail(ctx context.Context, params *paymenttype.QueryHongBaoDetailParams) (*paymenttype.HongBaoResult, error)
	// QueryHongBaoList 查询红包记录列表
	QueryHongBaoList(ctx context.Context, params *paymenttype.QueryHongBaoListParams) (*paymenttype.HongBaoResult, error)
	// GrabHongBao 领取红包
	GrabHongBao(ctx context.Context, params *paymenttype.GrabHongBaoParams) (*paymenttype.HongBaoResult, error)
}
