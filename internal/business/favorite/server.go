package favorite

import (
	"context"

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

// BatchGetItems 透传收藏标识并批量获取内容
func (server *server) BatchGetItems(ctx context.Context, request *favoriterpc.BatchGetItemsRequest) (*favoriterpc.BatchGetItemsResponse, error) {
	result, err := server.implementation.BatchGetItems(ctx, request.GetIds())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏查询结果不能为空")
	}
	return &favoriterpc.BatchGetItemsResponse{Result: result}, nil
}

// BatchDelete 透传收藏标识并批量删除
func (server *server) BatchDelete(ctx context.Context, request *favoriterpc.BatchDeleteRequest) (*favoriterpc.BatchDeleteResponse, error) {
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

// Share 透传收藏分享参数并发起分享
func (server *server) Share(ctx context.Context, request *favoriterpc.ShareRequest) (*favoriterpc.ShareResponse, error) {
	result, err := server.implementation.Share(ctx, request.GetReceiver(), request.GetIds(), request.GetScene())
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, status.Error(codes.Internal, "收藏分享结果不能为空")
	}
	return &favoriterpc.ShareResponse{Result: result}, nil
}

// CheckCDN 透传媒体检查项并查询收藏媒体 CDN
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

// validateCDNItems 只检查媒体项结构是否存在，字段业务值交给下游校验
func validateCDNItems(items []*favoritetype.CDNItem) error {
	for _, item := range items {
		if item == nil {
			return status.Error(codes.InvalidArgument, "收藏媒体检查项不能为空")
		}
	}
	return nil
}
