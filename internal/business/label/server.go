package label

import (
	"context"
	"strings"

	labelability "github.com/golemwx/sdk/business/label"
	labelrpc "github.com/golemwx/sdk/internal/rpc/label"
	labeltype "github.com/golemwx/sdk/types/label"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将联系人标签业务交给 frame
type server struct {
	labelrpc.UnimplementedServiceServer                      // 服务基础实现
	implementation                      labelability.Ability // frame 标签业务实现
}

var _ labelrpc.ServiceServer = (*server)(nil)

// Register 注册联系人标签业务服务
func Register(target *grpc.Server, implementation labelability.Ability) {
	if implementation != nil {
		labelrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// List 查询账号标签列表
func (server *server) List(ctx context.Context, request *labelrpc.ListRequest) (*labelrpc.ListResponse, error) {
	labels, err := server.implementation.List(ctx)
	if err != nil {
		return nil, err
	}
	return &labelrpc.ListResponse{Labels: labels}, nil
}

// Add 校验标签名称后新增联系人标签
func (server *server) Add(ctx context.Context, request *labelrpc.AddRequest) (*labelrpc.AddResponse, error) {
	if err := validateName(request.GetName()); err != nil {
		return nil, err
	}
	result, err := server.implementation.Add(ctx, request.GetName())
	if err != nil {
		return nil, err
	}
	if err := validateResult(result); err != nil {
		return nil, err
	}
	return &labelrpc.AddResponse{Label: result}, nil
}

// Delete 校验标签标识后删除联系人标签
func (server *server) Delete(ctx context.Context, request *labelrpc.DeleteRequest) (*labelrpc.DeleteResponse, error) {
	if err := validateIDs(request.GetIds(), false); err != nil {
		return nil, err
	}
	return &labelrpc.DeleteResponse{}, server.implementation.Delete(ctx, request.GetIds())
}

// Update 校验标签标识与名称后修改联系人标签
func (server *server) Update(ctx context.Context, request *labelrpc.UpdateRequest) (*labelrpc.UpdateResponse, error) {
	if request.GetID() == 0 {
		return nil, status.Error(codes.InvalidArgument, "标签标识必须为正数")
	}
	if err := validateName(request.GetName()); err != nil {
		return nil, err
	}
	return &labelrpc.UpdateResponse{}, server.implementation.Update(ctx, request.GetID(), request.GetName())
}

// ModifyContactLabels 校验联系人和标签集合后替换关系
func (server *server) ModifyContactLabels(ctx context.Context, request *labelrpc.ModifyContactLabelsRequest) (*labelrpc.ModifyContactLabelsResponse, error) {
	if err := validateUsernames(request.GetUsernames()); err != nil {
		return nil, err
	}
	if err := validateIDs(request.GetIds(), true); err != nil {
		return nil, err
	}
	return &labelrpc.ModifyContactLabelsResponse{}, server.implementation.ModifyContactLabels(ctx, request.GetUsernames(), request.GetIds())
}

// validateName 检查标签名称是否为空白
func validateName(name string) error {
	if strings.TrimSpace(name) == "" {
		return status.Error(codes.InvalidArgument, "标签名称不能为空或空白")
	}
	return nil
}

// validateIDs 检查标签标识，允许空列表时表示清除全部标签
func validateIDs(ids []uint32, allowEmpty bool) error {
	if len(ids) == 0 && !allowEmpty {
		return status.Error(codes.InvalidArgument, "标签标识不能为空")
	}
	for _, id := range ids {
		if id == 0 {
			return status.Error(codes.InvalidArgument, "标签标识必须为正数")
		}
	}
	return nil
}

// validateUsernames 检查联系人用户名列表
func validateUsernames(usernames []string) error {
	if len(usernames) == 0 {
		return status.Error(codes.InvalidArgument, "联系人用户名不能为空")
	}
	for _, username := range usernames {
		if strings.TrimSpace(username) == "" {
			return status.Error(codes.InvalidArgument, "联系人用户名不能为空或空白")
		}
	}
	return nil
}

// validateResult 检查新增标签是否返回完整公开资料
func validateResult(result *labeltype.Label) error {
	if result == nil || result.GetID() == 0 || strings.TrimSpace(result.GetName()) == "" {
		return status.Error(codes.Internal, "新增标签结果缺少标识或名称")
	}
	return nil
}
