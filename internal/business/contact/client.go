// Package contact 包装联系人业务 RPC
package contact

import (
	"context"

	"github.com/golemwx/sdk/internal/fault"
	contactrpc "github.com/golemwx/sdk/internal/rpc/contact"
	contacttype "github.com/golemwx/sdk/types/contact"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开联系人能力
type Client struct {
	remote contactrpc.ContactServiceClient // 传输客户端
}

// NewClient 构造联系人业务客户端
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: contactrpc.NewContactServiceClient(connection)}
}

// Get 按查询键读取联系人
func (client *Client) Get(ctx context.Context, key string) (*contacttype.Contact, error) {
	if err := fault.Context(ctx, "contact.get"); err != nil {
		return nil, err
	}
	response, err := client.remote.Get(ctx, &contactrpc.KeyRequest{Key: key})
	if err != nil {
		return nil, err
	}
	return response.GetContact(), nil
}

// List 读取联系人列表
func (client *Client) List(ctx context.Context) ([]*contacttype.Contact, error) {
	if err := fault.Context(ctx, "contact.list"); err != nil {
		return nil, err
	}
	response, err := client.remote.List(ctx, &contactrpc.ListRequest{})
	if err != nil {
		return nil, err
	}
	return response.GetContacts(), nil
}

// SetRemark 修改备注并检查响应业务状态
func (client *Client) SetRemark(ctx context.Context, key, remark string) error {
	if err := fault.Context(ctx, "contact.set_remark"); err != nil {
		return err
	}
	response, err := client.remote.SetRemark(ctx, &contactrpc.SetRemarkRequest{Key: key, Remark: remark})
	if err != nil {
		return err
	}
	return checkResult(response.Code, response.Message)
}

// Search 搜索联系人
func (client *Client) Search(ctx context.Context, key string) (*contacttype.Contact, error) {
	if err := fault.Context(ctx, "contact.search"); err != nil {
		return nil, err
	}
	response, err := client.remote.Search(ctx, &contactrpc.KeyRequest{Key: key})
	if err != nil {
		return nil, err
	}
	return response.GetContact(), nil
}

// BlacklistAdd 添加黑名单
func (client *Client) BlacklistAdd(ctx context.Context, key string) error {
	if err := fault.Context(ctx, "contact.blacklist_add"); err != nil {
		return err
	}
	response, err := client.remote.BlacklistAdd(ctx, &contactrpc.KeyRequest{Key: key})
	if err != nil {
		return err
	}
	return checkResult(response.Code, response.Message)
}

// BlacklistRemove 移除黑名单
func (client *Client) BlacklistRemove(ctx context.Context, key string) error {
	if err := fault.Context(ctx, "contact.blacklist_remove"); err != nil {
		return err
	}
	response, err := client.remote.BlacklistRemove(ctx, &contactrpc.KeyRequest{Key: key})
	if err != nil {
		return err
	}
	return checkResult(response.Code, response.Message)
}

// Delete 删除联系人
func (client *Client) Delete(ctx context.Context, key string) error {
	if err := fault.Context(ctx, "contact.delete"); err != nil {
		return err
	}
	response, err := client.remote.Delete(ctx, &contactrpc.KeyRequest{Key: key})
	if err != nil {
		return err
	}
	return checkResult(response.Code, response.Message)
}

// GetOwner 获取管理员
func (client *Client) GetOwner(ctx context.Context) (*contacttype.Contact, error) {
	if err := fault.Context(ctx, "contact.get_owner"); err != nil {
		return nil, err
	}
	response, err := client.remote.GetOwner(ctx, &contactrpc.GetOwnerRequest{})
	if err != nil {
		return nil, err
	}
	return response.GetContact(), nil
}

// checkResult 将非零业务状态转换为公开错误
func checkResult(code int32, message string) error {
	if code != 0 {
		return status.Error(codes.Internal, message)
	}
	return nil
}
