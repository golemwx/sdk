// Package label 包装联系人标签业务 RPC
package label

import (
	"context"

	labelability "github.com/golemwx/sdk/business/label"
	"github.com/golemwx/sdk/internal/fault"
	labelrpc "github.com/golemwx/sdk/internal/rpc/label"
	labeltype "github.com/golemwx/sdk/types/label"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开联系人标签能力
type Client struct {
	remote labelrpc.ServiceClient // 生成的传输客户端
}

var _ labelability.Ability = (*Client)(nil)

// NewClient 构造连接上的联系人标签能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: labelrpc.NewServiceClient(connection)}
}

// List 获取账号标签列表
func (client *Client) List(ctx context.Context) ([]*labeltype.Label, error) {
	if err := fault.Context(ctx, "label.list"); err != nil {
		return nil, err
	}
	response, err := client.remote.List(ctx, &labelrpc.ListRequest{})
	if err != nil {
		return nil, err
	}
	return response.GetLabels(), nil
}

// Add 新增联系人标签
func (client *Client) Add(ctx context.Context, name string) (*labeltype.Label, error) {
	if err := fault.Context(ctx, "label.add"); err != nil {
		return nil, err
	}
	if err := validateName(name); err != nil {
		return nil, err
	}
	response, err := client.remote.Add(ctx, &labelrpc.AddRequest{Name: name})
	if err != nil {
		return nil, err
	}
	if err := validateResult(response.GetLabel()); err != nil {
		return nil, err
	}
	return response.GetLabel(), nil
}

// Delete 删除联系人标签
func (client *Client) Delete(ctx context.Context, ids []uint32) error {
	if err := fault.Context(ctx, "label.delete"); err != nil {
		return err
	}
	if err := validateIDs(ids, false); err != nil {
		return err
	}
	_, err := client.remote.Delete(ctx, &labelrpc.DeleteRequest{Ids: ids})
	return err
}

// Update 修改标签名称
func (client *Client) Update(ctx context.Context, id uint32, name string) error {
	if err := fault.Context(ctx, "label.update"); err != nil {
		return err
	}
	if id == 0 {
		return status.Error(codes.InvalidArgument, "标签标识必须为正数")
	}
	if err := validateName(name); err != nil {
		return err
	}
	_, err := client.remote.Update(ctx, &labelrpc.UpdateRequest{ID: id, Name: name})
	return err
}

// ModifyContactLabels 替换指定联系人的标签集合，空 ids 表示清空标签
func (client *Client) ModifyContactLabels(ctx context.Context, usernames []string, ids []uint32) error {
	if err := fault.Context(ctx, "label.modify_contact_labels"); err != nil {
		return err
	}
	if err := validateUsernames(usernames); err != nil {
		return err
	}
	if err := validateIDs(ids, true); err != nil {
		return err
	}
	_, err := client.remote.ModifyContactLabels(ctx, &labelrpc.ModifyContactLabelsRequest{Usernames: usernames, Ids: ids})
	return err
}
