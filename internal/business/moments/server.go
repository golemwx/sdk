package moments

import (
	"context"

	momentsability "github.com/golemwx/sdk/business/moments"
	momentsrpc "github.com/golemwx/sdk/internal/rpc/moments"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将朋友圈业务交给 frame
type server struct {
	momentsrpc.UnimplementedServiceServer                        // 服务基础实现
	implementation                        momentsability.Ability // frame 朋友圈实现
}

var _ momentsrpc.ServiceServer = (*server)(nil)

// Register 注册朋友圈业务服务
func Register(target *grpc.Server, implementation momentsability.Ability) {
	if implementation != nil {
		momentsrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// Timeline 获取朋友圈时间线
func (server *server) Timeline(ctx context.Context, request *momentsrpc.TimelineRequest) (*momentsrpc.TimelineResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈时间线参数不能为空")
	}
	result, err := server.implementation.Timeline(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈时间线结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.TimelineResponse{Result: result}, nil
}

// UserPage 获取指定用户朋友圈
func (server *server) UserPage(ctx context.Context, request *momentsrpc.UserPageRequest) (*momentsrpc.UserPageResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈用户页参数不能为空")
	}
	result, err := server.implementation.UserPage(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈用户页结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.UserPageResponse{Result: result}, nil
}

// Detail 查询单条朋友圈
func (server *server) Detail(ctx context.Context, request *momentsrpc.DetailRequest) (*momentsrpc.DetailResponse, error) {
	result, err := server.implementation.Detail(ctx, request.GetID())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈详情不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.DetailResponse{Result: result}, nil
}

// Post 发布朋友圈
func (server *server) Post(ctx context.Context, request *momentsrpc.PostRequest) (*momentsrpc.PostResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈发布参数不能为空")
	}
	result, err := server.implementation.Post(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈发布结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.PostResponse{Result: result}, nil
}

// Comment 发表评论或点赞
func (server *server) Comment(ctx context.Context, request *momentsrpc.CommentRequest) (*momentsrpc.CommentResponse, error) {
	params := request.GetParams()
	if params == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈评论参数不能为空")
	}
	result, err := server.implementation.Comment(ctx, params)
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈评论结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.CommentResponse{Result: result}, nil
}

// Operate 批量操作朋友圈
func (server *server) Operate(ctx context.Context, request *momentsrpc.OperateRequest) (*momentsrpc.OperateResponse, error) {
	if err := validateOperations(request.GetOperations()); err != nil {
		return nil, err
	}
	result, err := server.implementation.Operate(ctx, request.GetOperations())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈操作结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.OperateResponse{Result: result}, nil
}

// Sync 获取一页朋友圈互动同步
func (server *server) Sync(ctx context.Context, request *momentsrpc.SyncRequest) (*momentsrpc.SyncResponse, error) {
	result, err := server.implementation.Sync(ctx, request.GetKey())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈同步结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.SyncResponse{Result: result}, nil
}

// Delete 删除朋友圈
func (server *server) Delete(ctx context.Context, request *momentsrpc.DeleteRequest) (*momentsrpc.DeleteResponse, error) {
	result, err := server.implementation.Delete(ctx, request.GetID())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈删除结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.DeleteResponse{Result: result}, nil
}

// SetPrivacy 设置朋友圈公开状态
func (server *server) SetPrivacy(ctx context.Context, request *momentsrpc.SetPrivacyRequest) (*momentsrpc.SetPrivacyResponse, error) {
	result, err := server.implementation.SetPrivacy(ctx, request.GetID(), request.GetPublic())
	if err != nil {
		return nil, err
	}
	result, err = requireResult(result, "朋友圈隐私设置结果不能为空")
	if err != nil {
		return nil, err
	}
	return &momentsrpc.SetPrivacyResponse{Result: result}, nil
}
