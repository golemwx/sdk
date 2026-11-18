package contact

import (
	"context"

	contactability "github.com/golemwx/sdk/business/contact"
	contactrpc "github.com/golemwx/sdk/internal/rpc/contact"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将联系人业务交给 frame
type server struct {
	contactrpc.UnimplementedContactServiceServer                        // 服务基础实现
	implementation                               contactability.Ability // frame 业务实现
}

// Register 注册已提供的联系人业务
func Register(target *grpc.Server, implementation contactability.Ability) {
	if implementation != nil {
		contactrpc.RegisterContactServiceServer(target, &server{implementation: implementation})
	}
}

// validateKey 检查查询键
func validateKey(request *contactrpc.KeyRequest) error {
	if request.GetKey() == "" {
		return status.Error(codes.InvalidArgument, "联系人查询键不能为空")
	}
	return nil
}

// Get 查询缓存联系人
func (server *server) Get(ctx context.Context, request *contactrpc.KeyRequest) (*contactrpc.ContactResponse, error) {
	if err := validateKey(request); err != nil {
		return nil, err
	}
	contact, err := server.implementation.Get(ctx, request.Key)
	return &contactrpc.ContactResponse{Contact: contact}, err
}

// List 查询全部联系人
func (server *server) List(ctx context.Context, request *contactrpc.ListRequest) (*contactrpc.ListResponse, error) {
	contacts, err := server.implementation.List(ctx)
	return &contactrpc.ListResponse{Contacts: contacts}, err
}

// SetRemark 修改备注
func (server *server) SetRemark(ctx context.Context, request *contactrpc.SetRemarkRequest) (*contactrpc.SetRemarkResponse, error) {
	if request.GetKey() == "" {
		return nil, status.Error(codes.InvalidArgument, "联系人查询键不能为空")
	}
	return &contactrpc.SetRemarkResponse{}, server.implementation.SetRemark(ctx, request.Key, request.Remark)
}

// Search 搜索联系人
func (server *server) Search(ctx context.Context, request *contactrpc.KeyRequest) (*contactrpc.ContactResponse, error) {
	if err := validateKey(request); err != nil {
		return nil, err
	}
	contact, err := server.implementation.Search(ctx, request.Key)
	return &contactrpc.ContactResponse{Contact: contact}, err
}

// BlacklistAdd 添加黑名单
func (server *server) BlacklistAdd(ctx context.Context, request *contactrpc.KeyRequest) (*contactrpc.BlacklistResponse, error) {
	if err := validateKey(request); err != nil {
		return nil, err
	}
	return &contactrpc.BlacklistResponse{}, server.implementation.BlacklistAdd(ctx, request.Key)
}

// BlacklistRemove 移除黑名单
func (server *server) BlacklistRemove(ctx context.Context, request *contactrpc.KeyRequest) (*contactrpc.BlacklistResponse, error) {
	if err := validateKey(request); err != nil {
		return nil, err
	}
	return &contactrpc.BlacklistResponse{}, server.implementation.BlacklistRemove(ctx, request.Key)
}

// Delete 删除联系人
func (server *server) Delete(ctx context.Context, request *contactrpc.KeyRequest) (*contactrpc.DeleteResponse, error) {
	if err := validateKey(request); err != nil {
		return nil, err
	}
	return &contactrpc.DeleteResponse{}, server.implementation.Delete(ctx, request.Key)
}

// GetOwner 查询管理员
func (server *server) GetOwner(ctx context.Context, request *contactrpc.GetOwnerRequest) (*contactrpc.ContactResponse, error) {
	owner, err := server.implementation.GetOwner(ctx)
	return &contactrpc.ContactResponse{Contact: owner}, err
}
