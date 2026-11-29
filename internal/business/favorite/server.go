package favorite

import (
	"context"
	"strings"

	favoriteability "github.com/golemwx/sdk/business/favorite"
	favoriterpc "github.com/golemwx/sdk/internal/rpc/favorite"
	favoritetype "github.com/golemwx/sdk/types/favorite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将收藏业务交给 frame
type server struct {
	favoriterpc.UnimplementedServiceServer                         // 服务基础实现
	implementation                         favoriteability.Ability // frame 收藏业务实现
}

var _ favoriterpc.ServiceServer = (*server)(nil)

// Register 注册收藏业务服务
func Register(target *grpc.Server, implementation favoriteability.Ability) {
	if implementation != nil {
		favoriterpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// GetInfo 获取收藏空间信息
func (server *server) GetInfo(ctx context.Context, request *favoriterpc.GetInfoRequest) (*favoriterpc.GetInfoResponse, error) {
	info, err := server.implementation.GetInfo(ctx)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, status.Error(codes.Internal, "收藏空间信息不能为空")
	}
	return &favoriterpc.GetInfoResponse{Info: info}, nil
}

// BatchGetItems 校验收藏标识后批量获取内容
func (server *server) BatchGetItems(ctx context.Context, request *favoriterpc.BatchGetItemsRequest) (*favoriterpc.BatchGetItemsResponse, error) {
	if err := validateIDs(request.GetIds()); err != nil {
		return nil, err
	}
	result, err := server.implementation.BatchGetItems(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏查询结果不能为空")
	}
	return &favoriterpc.BatchGetItemsResponse{Result: result}, nil
}

// BatchDelete 校验收藏标识后批量删除
func (server *server) BatchDelete(ctx context.Context, request *favoriterpc.BatchDeleteRequest) (*favoriterpc.BatchDeleteResponse, error) {
	if err := validateIDs(request.GetIds()); err != nil {
		return nil, err
	}
	result, err := server.implementation.BatchDelete(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏删除结果不能为空")
	}
	return &favoriterpc.BatchDeleteResponse{Result: result}, nil
}

// Sync 通过调用方提供的游标获取一页收藏变更
func (server *server) Sync(ctx context.Context, request *favoriterpc.SyncRequest) (*favoriterpc.SyncResponse, error) {
	result, err := server.implementation.Sync(ctx, request.GetKey())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏同步结果不能为空")
	}
	return &favoriterpc.SyncResponse{Result: result}, nil
}

// Share 校验接收者及收藏标识后发起分享
func (server *server) Share(ctx context.Context, request *favoriterpc.ShareRequest) (*favoriterpc.ShareResponse, error) {
	if err := validateShare(request.GetReceiver(), request.GetIds()); err != nil {
		return nil, err
	}
	result, err := server.implementation.Share(ctx, request.GetReceiver(), request.GetIds(), request.GetScene())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏分享结果不能为空")
	}
	return &favoriterpc.ShareResponse{Result: result}, nil
}

// CheckCDN 校验媒体列表后查询收藏媒体 CDN
func (server *server) CheckCDN(ctx context.Context, request *favoriterpc.CheckCDNRequest) (*favoriterpc.CheckCDNResponse, error) {
	if err := validateCDNItems(request.GetItems()); err != nil {
		return nil, err
	}
	result, err := server.implementation.CheckCDN(ctx, request.GetItems())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏媒体 CDN 检查结果不能为空")
	}
	return &favoriterpc.CheckCDNResponse{Result: result}, nil
}

// validateIDs 检查批量收藏操作的标识
func validateIDs(ids []int32) error {
	if len(ids) == 0 {
		return status.Error(codes.InvalidArgument, "收藏标识不能为空")
	}
	for _, id := range ids {
		if id <= 0 {
			return status.Error(codes.InvalidArgument, "收藏标识必须为正数")
		}
	}
	return nil
}

// validateShare 检查收藏分享的接收者和标识
func validateShare(receiver string, ids []uint32) error {
	if strings.TrimSpace(receiver) == "" {
		return status.Error(codes.InvalidArgument, "分享接收者不能为空或空白")
	}
	if len(ids) == 0 {
		return status.Error(codes.InvalidArgument, "收藏标识不能为空")
	}
	for _, id := range ids {
		if id == 0 {
			return status.Error(codes.InvalidArgument, "收藏标识必须为正数")
		}
	}
	return nil
}

// validateCDNItems 检查收藏媒体检查项
func validateCDNItems(items []*favoritetype.CDNItem) error {
	if len(items) == 0 {
		return status.Error(codes.InvalidArgument, "收藏媒体检查项不能为空")
	}
	for _, item := range items {
		if item == nil {
			return status.Error(codes.InvalidArgument, "收藏媒体检查项不能为空")
		}
	}
	return nil
}
