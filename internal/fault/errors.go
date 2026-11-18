// Package fault 提供内部边界的上下文检查与回调保护
package fault

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Context 检查空上下文、取消和超时
func Context(ctx context.Context, operation string) error {
	if ctx == nil {
		return status.Error(codes.InvalidArgument, operation+": 上下文不能为空")
	}
	return status.FromContextError(ctx.Err()).Err()
}

// Protect 将当前回调中的 panic 转换为公开错误，不跨 goroutine 捕获
func Protect(operation string, callback func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("插件回调发生 panic", "operation", operation)
			err = status.Error(codes.Internal, operation+": 插件回调发生 panic")
		}
	}()
	return callback()
}

// Status 仅在 RPC 边界统一上下文错误和未分类错误，不映射另一套错误码
func Status(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return status.FromContextError(err).Err()
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	slog.Error("RPC 处理失败", "error", err)
	return status.Error(codes.Internal, "调用失败")
}
