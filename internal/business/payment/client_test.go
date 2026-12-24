package payment

import (
	"context"
	"net"
	"testing"
	"time"

	paymentability "github.com/golemwx/sdk/business/payment"
	"github.com/golemwx/sdk/internal/transport"
	paymenttype "github.com/golemwx/sdk/types/payment"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// paymentImplementation 记录支付 RPC 参数并返回公开结果
type paymentImplementation struct {
	calls   []string // 收到的业务调用
	url     string   // 收到的红包地址
	missing bool     // 返回空结果
}

// GetBankCardList 返回银行卡结果
func (implementation *paymentImplementation) GetBankCardList(ctx context.Context) (*paymenttype.TenPayResult, error) {
	implementation.calls = append(implementation.calls, "GetBankCardList")
	if implementation.missing {
		return nil, nil
	}
	return &paymenttype.TenPayResult{Code: 1, Text: "cards"}, nil
}

// GeneratePayQCode 返回二维码结果
func (implementation *paymentImplementation) GeneratePayQCode(ctx context.Context) (*paymenttype.QRCodeResult, error) {
	implementation.calls = append(implementation.calls, "GeneratePayQCode")
	return &paymenttype.QRCodeResult{QRCodeURL: "https://example.test/qr"}, nil
}

// CollectMoney 返回收款结果
func (implementation *paymentImplementation) CollectMoney(ctx context.Context, params *paymenttype.CollectMoneyParams) (*paymenttype.TenPayResult, error) {
	implementation.calls = append(implementation.calls, "CollectMoney")
	return &paymenttype.TenPayResult{Text: params.GetTransferID()}, nil
}

// QueryHongBaoDetail 返回红包详情
func (implementation *paymentImplementation) QueryHongBaoDetail(ctx context.Context, params *paymenttype.QueryHongBaoDetailParams) (*paymenttype.HongBaoResult, error) {
	implementation.calls = append(implementation.calls, "QueryHongBaoDetail")
	implementation.url = params.GetNativeURL()
	return &paymenttype.HongBaoResult{Text: []byte("detail")}, nil
}

// QueryHongBaoList 返回红包列表
func (implementation *paymentImplementation) QueryHongBaoList(ctx context.Context, params *paymenttype.QueryHongBaoListParams) (*paymenttype.HongBaoResult, error) {
	implementation.calls = append(implementation.calls, "QueryHongBaoList")
	implementation.url = params.GetNativeURL()
	return &paymenttype.HongBaoResult{Text: []byte("list")}, nil
}

// GrabHongBao 返回领取红包结果
func (implementation *paymentImplementation) GrabHongBao(ctx context.Context, params *paymenttype.GrabHongBaoParams) (*paymenttype.HongBaoResult, error) {
	implementation.calls = append(implementation.calls, "GrabHongBao")
	implementation.url = params.GetNativeURL()
	return &paymenttype.HongBaoResult{Text: []byte("grab")}, nil
}

// connectPaymentService 建立经过真实编解码和错误拦截器的内存连接
func connectPaymentService(test *testing.T, implementation paymentability.Ability) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///payment-test",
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

// TestPaymentServiceBoundary 验证支付能力完整穿过 gRPC 编解码
func TestPaymentServiceBoundary(test *testing.T) {
	implementation := &paymentImplementation{}
	client := connectPaymentService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if result, err := client.GetBankCardList(ctx); err != nil || result.GetCode() != 1 {
		test.Fatalf("银行卡列表未传递：%v %v", result, err)
	}
	if result, err := client.GeneratePayQCode(ctx); err != nil || result.GetQRCodeURL() != "https://example.test/qr" {
		test.Fatalf("收款二维码未传递：%v %v", result, err)
	}
	if result, err := client.CollectMoney(ctx, &paymenttype.CollectMoneyParams{TransferID: "transfer"}); err != nil || result.GetText() != "transfer" {
		test.Fatalf("收款结果未传递：%v %v", result, err)
	}
	if result, err := client.QueryHongBaoDetail(ctx, &paymenttype.QueryHongBaoDetailParams{NativeURL: "https://example.test/d"}); err != nil || string(result.GetText()) != "detail" || implementation.url != "https://example.test/d" {
		test.Fatalf("红包详情未传递：%v %v", result, err)
	}
	if result, err := client.QueryHongBaoList(ctx, &paymenttype.QueryHongBaoListParams{NativeURL: "https://example.test/l"}); err != nil || string(result.GetText()) != "list" || implementation.url != "https://example.test/l" {
		test.Fatalf("红包列表未传递：%v %v", result, err)
	}
	if result, err := client.GrabHongBao(ctx, &paymenttype.GrabHongBaoParams{NativeURL: "https://example.test/g"}); err != nil || string(result.GetText()) != "grab" || implementation.url != "https://example.test/g" {
		test.Fatalf("领取红包未传递：%v %v", result, err)
	}
	if len(implementation.calls) != 6 {
		test.Fatalf("支付业务方法未全部调用：%v", implementation.calls)
	}
}

// TestPaymentClientContext 验证全部支付入口拒绝空上下文和空参数
func TestPaymentClientContext(test *testing.T) {
	client := &Client{}
	operations := []func() error{
		func() error { _, err := client.GetBankCardList(nil); return err },
		func() error { _, err := client.GeneratePayQCode(nil); return err },
		func() error { _, err := client.CollectMoney(nil, &paymenttype.CollectMoneyParams{}); return err },
		func() error {
			_, err := client.QueryHongBaoDetail(nil, &paymenttype.QueryHongBaoDetailParams{})
			return err
		},
		func() error {
			_, err := client.QueryHongBaoList(nil, &paymenttype.QueryHongBaoListParams{})
			return err
		},
		func() error { _, err := client.GrabHongBao(nil, &paymenttype.GrabHongBaoParams{}); return err },
	}
	for _, call := range operations {
		if err := call(); err == nil {
			test.Fatal("支付入口必须拒绝空上下文")
		}
	}
	for _, call := range []func() error{
		func() error { _, err := client.CollectMoney(context.Background(), nil); return err },
		func() error { _, err := client.QueryHongBaoDetail(context.Background(), nil); return err },
		func() error { _, err := client.QueryHongBaoList(context.Background(), nil); return err },
		func() error { _, err := client.GrabHongBao(context.Background(), nil); return err },
	} {
		if err := call(); status.Code(err) != codes.InvalidArgument {
			test.Fatalf("空参数应返回 InvalidArgument：%v", err)
		}
	}
}

// TestPaymentMissingResult 验证下游空结果不会冒充成功
func TestPaymentMissingResult(test *testing.T) {
	client := connectPaymentService(test, &paymentImplementation{missing: true})
	if _, err := client.GetBankCardList(context.Background()); status.Code(err) != codes.Internal {
		test.Fatalf("空银行卡结果应返回 Internal：%v", err)
	}
}
