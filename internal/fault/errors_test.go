package fault

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestStatusBoundary 验证标准 gRPC 分类直接保留，只归一化上下文和普通错误
func TestStatusBoundary(test *testing.T) {
	for _, code := range []codes.Code{codes.InvalidArgument, codes.PermissionDenied, codes.NotFound, codes.AlreadyExists, codes.Unavailable, codes.Internal} {
		original := status.Error(code, "说明")
		if Status(original) != original {
			test.Fatalf("标准状态不应再编码或复制：%v", code)
		}
	}
	if status.Code(Status(context.Canceled)) != codes.Canceled || status.Code(Status(context.DeadlineExceeded)) != codes.DeadlineExceeded {
		test.Fatal("上下文错误分类丢失")
	}
	if status.Convert(Status(errors.New("secret-value"))).Message() == "secret-value" {
		test.Fatal("未分类内部错误不能直接暴露")
	}
}
