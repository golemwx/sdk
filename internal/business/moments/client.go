// Package moments 包装朋友圈业务 RPC
package moments

import (
	"context"

	momentsability "github.com/golemwx/sdk/business/moments"
	"github.com/golemwx/sdk/internal/fault"
	momentsrpc "github.com/golemwx/sdk/internal/rpc/moments"
	momentstype "github.com/golemwx/sdk/types/moments"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开朋友圈能力
type Client struct {
	remote momentsrpc.ServiceClient // 生成的传输客户端
}

var _ momentsability.Ability = (*Client)(nil)

// NewClient 构造连接上的朋友圈能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: momentsrpc.NewServiceClient(connection)}
}

// Timeline 获取朋友圈时间线
func (client *Client) Timeline(ctx context.Context, params *momentstype.TimelineParams) (*momentstype.TimelineResult, error) {
	if err := fault.Context(ctx, "moments.timeline"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈时间线参数不能为空")
	}
	response, err := client.remote.Timeline(ctx, &momentsrpc.TimelineRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈时间线结果不能为空")
}

// UserPage 获取指定用户朋友圈
func (client *Client) UserPage(ctx context.Context, params *momentstype.UserPageParams) (*momentstype.UserPageResult, error) {
	if err := fault.Context(ctx, "moments.user_page"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈用户页参数不能为空")
	}
	response, err := client.remote.UserPage(ctx, &momentsrpc.UserPageRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈用户页结果不能为空")
}

// Detail 查询单条朋友圈
func (client *Client) Detail(ctx context.Context, id uint64) (*momentstype.DetailResult, error) {
	if err := fault.Context(ctx, "moments.detail"); err != nil {
		return nil, err
	}
	response, err := client.remote.Detail(ctx, &momentsrpc.DetailRequest{ID: id})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈详情不能为空")
}

// Post 发布朋友圈
func (client *Client) Post(ctx context.Context, params *momentstype.PostParams) (*momentstype.PostResult, error) {
	if err := fault.Context(ctx, "moments.post"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈发布参数不能为空")
	}
	response, err := client.remote.Post(ctx, &momentsrpc.PostRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈发布结果不能为空")
}

// Comment 发表评论或点赞
func (client *Client) Comment(ctx context.Context, params *momentstype.CommentParams) (*momentstype.CommentResult, error) {
	if err := fault.Context(ctx, "moments.comment"); err != nil {
		return nil, err
	}
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈评论参数不能为空")
	}
	response, err := client.remote.Comment(ctx, &momentsrpc.CommentRequest{Params: params})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈评论结果不能为空")
}

// Operate 批量操作朋友圈
func (client *Client) Operate(ctx context.Context, operations []*momentstype.Operation) (*momentstype.OperateResult, error) {
	if err := fault.Context(ctx, "moments.operate"); err != nil {
		return nil, err
	}
	if err := validateOperations(operations); err != nil {
		return nil, err
	}
	response, err := client.remote.Operate(ctx, &momentsrpc.OperateRequest{Operations: operations})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈操作结果不能为空")
}

// Sync 获取一页朋友圈互动同步
func (client *Client) Sync(ctx context.Context, key []byte) (*momentstype.SyncResult, error) {
	if err := fault.Context(ctx, "moments.sync"); err != nil {
		return nil, err
	}
	response, err := client.remote.Sync(ctx, &momentsrpc.SyncRequest{Key: key})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈同步结果不能为空")
}

// Delete 删除朋友圈
func (client *Client) Delete(ctx context.Context, id uint64) (*momentstype.OperateResult, error) {
	if err := fault.Context(ctx, "moments.delete"); err != nil {
		return nil, err
	}
	response, err := client.remote.Delete(ctx, &momentsrpc.DeleteRequest{ID: id})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈删除结果不能为空")
}

// SetPrivacy 设置朋友圈公开状态
func (client *Client) SetPrivacy(ctx context.Context, id uint64, public bool) (*momentstype.OperateResult, error) {
	if err := fault.Context(ctx, "moments.set_privacy"); err != nil {
		return nil, err
	}
	response, err := client.remote.SetPrivacy(ctx, &momentsrpc.SetPrivacyRequest{ID: id, Public: public})
	if err != nil {
		return nil, err
	}
	return requireResult(response.GetResult(), "朋友圈隐私设置结果不能为空")
}

// validateOperations 检查操作列表中的空元素
func validateOperations(operations []*momentstype.Operation) error {
	for _, operation := range operations {
		if operation == nil {
			return status.Error(codes.InvalidArgument, "朋友圈操作项不能为空")
		}
	}
	return nil
}

// requireResult 检查下游返回的必选结果
func requireResult[T any](result *T, message string) (*T, error) {
	if result == nil {
		return nil, status.Error(codes.Internal, message)
	}
	return result, nil
}
