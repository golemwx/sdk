package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	cdnrpc "github.com/golemwx/sdk/internal/rpc/cdn"
	cdntype "github.com/golemwx/sdk/types/cdn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// boundaryServer 用同一组处理结果覆盖普通与流式 RPC
type boundaryServer struct {
	healthrpc.UnimplementedHealthServer // 未使用方法的默认实现
}

// Check 返回由请求指定的普通 RPC 结果
func (*boundaryServer) Check(ctx context.Context, request *healthrpc.HealthCheckRequest) (*healthrpc.HealthCheckResponse, error) {
	if err := boundaryError(request.Service); err != nil {
		return nil, err
	}
	return &healthrpc.HealthCheckResponse{Status: healthrpc.HealthCheckResponse_SERVING}, nil
}

// Watch 返回由请求指定的流式 RPC 结果
func (*boundaryServer) Watch(request *healthrpc.HealthCheckRequest, stream grpc.ServerStreamingServer[healthrpc.HealthCheckResponse]) error {
	if err := boundaryError(request.Service); err != nil {
		return err
	}
	return stream.Send(&healthrpc.HealthCheckResponse{Status: healthrpc.HealthCheckResponse_SERVING})
}

// uploadBoundaryServer 覆盖客户端流式 RPC 的处理边界
type uploadBoundaryServer struct {
	cdnrpc.UnimplementedServiceServer // 未使用方法的默认实现
}

// UploadFile 接收首帧后返回指定结果，成功时等待客户端正常结束数据流
func (*uploadBoundaryServer) UploadFile(stream cdnrpc.Service_UploadFileServer) error {
	request, err := stream.Recv()
	if err != nil {
		return err
	}
	if err := boundaryError(request.GetMetadata().GetName()); err != nil {
		return err
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		return status.Error(codes.InvalidArgument, "客户端流未正常结束")
	}
	return stream.SendAndClose(&cdnrpc.FileUploadResponse{})
}

// boundaryError 模拟业务回调的各类错误与 panic
func boundaryError(name string) error {
	switch name {
	case "ordinary":
		return errors.New("不能向调用方泄漏的内部说明")
	case "status":
		return status.Error(codes.NotFound, "目标不存在")
	case "canceled":
		return fmt.Errorf("处理已停止：%w", context.Canceled)
	case "deadline":
		return fmt.Errorf("处理已超时：%w", context.DeadlineExceeded)
	case "panic":
		panic("不能向调用方泄漏的 panic 内容")
	default:
		return nil
	}
}

// TestServerErrorBoundary 验证普通、客户端流与服务端流 RPC 的错误编码和故障后存活
func TestServerErrorBoundary(test *testing.T) {
	listener := bufconn.Listen(1 << 20)
	server := Server(nil)
	healthrpc.RegisterHealthServer(server, &boundaryServer{})
	cdnrpc.RegisterServiceServer(server, &uploadBoundaryServer{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	test.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
		<-done
	})

	connection, err := grpc.NewClient("passthrough:///transport-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	client := healthrpc.NewHealthClient(connection)
	uploadClient := cdnrpc.NewServiceClient(connection)
	cases := []struct {
		name    string     // 服务端结果
		code    codes.Code // 预期公开分类
		message string     // 预期公开说明
	}{
		{name: "ordinary", code: codes.Internal, message: "调用失败"},
		{name: "status", code: codes.NotFound, message: "目标不存在"},
		{name: "canceled", code: codes.Canceled, message: "处理已停止：context canceled"},
		{name: "deadline", code: codes.DeadlineExceeded, message: "处理已超时：context deadline exceeded"},
		{name: "panic", code: codes.Internal, message: "rpc.handler: 插件回调发生 panic"},
	}
	for _, mode := range []string{"unary", "server_stream", "client_stream"} {
		test.Run(mode, func(test *testing.T) {
			for _, item := range cases {
				test.Run(item.name, func(test *testing.T) {
					ctx, cancel := context.WithTimeout(test.Context(), 5*time.Second)
					defer cancel()
					request := &healthrpc.HealthCheckRequest{Service: item.name}
					switch mode {
					case "server_stream":
						stream, err := client.Watch(ctx, request)
						if err != nil {
							test.Fatal(err)
						}
						_, err = stream.Recv()
						if status.Code(err) != item.code || status.Convert(err).Message() != item.message {
							test.Fatalf("流式 RPC 错误未统一转换：%v", err)
						}
					case "client_stream":
						stream, err := uploadClient.UploadFile(ctx)
						if err != nil {
							test.Fatal(err)
						}
						if err := stream.Send(&cdnrpc.FileUploadRequest{Data: &cdnrpc.FileUploadRequest_Metadata{
							Metadata: &cdntype.FileUploadMetadata{Name: item.name},
						}}); err != nil {
							test.Fatal(err)
						}
						_, err = stream.CloseAndRecv()
						if status.Code(err) != item.code || status.Convert(err).Message() != item.message {
							test.Fatalf("客户端流 RPC 错误未统一转换：%v", err)
						}
					default:
						_, err := client.Check(ctx, request)
						if status.Code(err) != item.code || status.Convert(err).Message() != item.message {
							test.Fatalf("普通 RPC 错误未统一转换：%v", err)
						}
					}

					response, err := client.Check(ctx, &healthrpc.HealthCheckRequest{})
					if err != nil || response.GetStatus() != healthrpc.HealthCheckResponse_SERVING {
						test.Fatalf("故障后普通 RPC 不可用：%v %v", response, err)
					}
					stream, err := client.Watch(ctx, &healthrpc.HealthCheckRequest{})
					if err != nil {
						test.Fatal(err)
					}
					response, err = stream.Recv()
					if err != nil || response.GetStatus() != healthrpc.HealthCheckResponse_SERVING {
						test.Fatalf("故障后流式 RPC 不可用：%v %v", response, err)
					}
					if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
						test.Fatalf("成功流未正常结束：%v", err)
					}
					upload, err := uploadClient.UploadFile(ctx)
					if err != nil {
						test.Fatal(err)
					}
					if err := upload.Send(&cdnrpc.FileUploadRequest{Data: &cdnrpc.FileUploadRequest_Metadata{
						Metadata: &cdntype.FileUploadMetadata{},
					}}); err != nil {
						test.Fatal(err)
					}
					if response, err := upload.CloseAndRecv(); err != nil || response == nil {
						test.Fatalf("故障后客户端流 RPC 不可用：%v %v", response, err)
					}
				})
			}
		})
	}
}
