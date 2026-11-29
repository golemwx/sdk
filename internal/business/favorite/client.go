// Package favorite 包装收藏业务 RPC
package favorite

import (
	"context"

	favoriteability "github.com/golemwx/sdk/business/favorite"
	"github.com/golemwx/sdk/internal/fault"
	favoriterpc "github.com/golemwx/sdk/internal/rpc/favorite"
	favoritetype "github.com/golemwx/sdk/types/favorite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开收藏能力
type Client struct {
	remote favoriterpc.ServiceClient // 生成的传输客户端
}

var _ favoriteability.Ability = (*Client)(nil)

// NewClient 构造连接上的收藏能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: favoriterpc.NewServiceClient(connection)}
}

// GetInfo 获取收藏空间信息
func (client *Client) GetInfo(ctx context.Context) (*favoritetype.Info, error) {
	if err := fault.Context(ctx, "favorite.get_info"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetInfo(ctx, &favoriterpc.GetInfoRequest{})
	if err != nil {
		return nil, err
	}
	if response.GetInfo() == nil {
		return nil, status.Error(codes.Internal, "收藏空间信息不能为空")
	}
	return response.GetInfo(), nil
}

// BatchGetItems 批量获取收藏内容
func (client *Client) BatchGetItems(ctx context.Context, ids []int32) (*favoritetype.BatchGetResult, error) {
	if err := fault.Context(ctx, "favorite.batch_get_items"); err != nil {
		return nil, err
	}
	if err := validateIDs(ids); err != nil {
		return nil, err
	}
	response, err := client.remote.BatchGetItems(ctx, &favoriterpc.BatchGetItemsRequest{Ids: ids})
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil {
		return nil, status.Error(codes.Internal, "收藏查询结果不能为空")
	}
	return response.GetResult(), nil
}

// BatchDelete 批量删除收藏并返回逐项结果
func (client *Client) BatchDelete(ctx context.Context, ids []int32) (*favoritetype.BatchDeleteResult, error) {
	if err := fault.Context(ctx, "favorite.batch_delete"); err != nil {
		return nil, err
	}
	if err := validateIDs(ids); err != nil {
		return nil, err
	}
	response, err := client.remote.BatchDelete(ctx, &favoriterpc.BatchDeleteRequest{Ids: ids})
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil {
		return nil, status.Error(codes.Internal, "收藏删除结果不能为空")
	}
	return response.GetResult(), nil
}

// Sync 获取一页收藏变更
func (client *Client) Sync(ctx context.Context, key []byte) (*favoritetype.SyncResult, error) {
	if err := fault.Context(ctx, "favorite.sync"); err != nil {
		return nil, err
	}
	response, err := client.remote.Sync(ctx, &favoriterpc.SyncRequest{Key: key})
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil {
		return nil, status.Error(codes.Internal, "收藏同步结果不能为空")
	}
	return response.GetResult(), nil
}

// Share 分享收藏并返回分享链接
func (client *Client) Share(ctx context.Context, receiver string, ids []uint32, scene uint32) (*favoritetype.ShareResult, error) {
	if err := fault.Context(ctx, "favorite.share"); err != nil {
		return nil, err
	}
	if err := validateShare(receiver, ids); err != nil {
		return nil, err
	}
	response, err := client.remote.Share(ctx, &favoriterpc.ShareRequest{Receiver: receiver, Ids: ids, Scene: scene})
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil {
		return nil, status.Error(codes.Internal, "收藏分享结果不能为空")
	}
	return response.GetResult(), nil
}

// CheckCDN 检查收藏媒体是否已存在
func (client *Client) CheckCDN(ctx context.Context, items []*favoritetype.CDNItem) (*favoritetype.CheckCDNResult, error) {
	if err := fault.Context(ctx, "favorite.check_cdn"); err != nil {
		return nil, err
	}
	if err := validateCDNItems(items); err != nil {
		return nil, err
	}
	response, err := client.remote.CheckCDN(ctx, &favoriterpc.CheckCDNRequest{Items: items})
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil {
		return nil, status.Error(codes.Internal, "收藏媒体 CDN 检查结果不能为空")
	}
	return response.GetResult(), nil
}
