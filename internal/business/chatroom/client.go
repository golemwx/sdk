// Package chatroom 包装群聊业务 RPC
package chatroom

import (
	"context"

	"github.com/golemwx/sdk/internal/fault"
	chatroomrpc "github.com/golemwx/sdk/internal/rpc/chatroom"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 实现公开群聊业务能力
type Client struct {
	remote chatroomrpc.ServiceClient // 传输客户端
}

// NewClient 构造群聊业务客户端
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: chatroomrpc.NewServiceClient(connection)}
}

// Create 创建群并返回群资料及成员处理结果
func (client *Client) Create(ctx context.Context, usernames []string) (*chatroomtype.CreateResult, error) {
	if err := fault.Context(ctx, "chatroom.create"); err != nil {
		return nil, err
	}
	response, err := client.remote.Create(ctx, &chatroomrpc.CreateRequest{Usernames: usernames})
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil {
		return nil, status.Error(codes.Internal, "创建群响应缺少结果")
	}
	return response.GetResult(), nil
}

// Info 读取群联系人资料快照
func (client *Client) Info(ctx context.Context, chatroom string) (*contacttype.Contact, error) {
	if err := fault.Context(ctx, "chatroom.info"); err != nil {
		return nil, err
	}
	response, err := client.remote.Info(ctx, &chatroomrpc.InfoRequest{Chatroom: chatroom})
	if err != nil {
		return nil, err
	}
	if response.GetChatroom() == nil {
		return nil, status.Error(codes.Internal, "群信息响应缺少联系人")
	}
	return response.GetChatroom(), nil
}

// Announcement 读取公告业务快照
func (client *Client) Announcement(ctx context.Context, chatroom string) (*chatroomtype.Announcement, error) {
	if err := fault.Context(ctx, "chatroom.announcement"); err != nil {
		return nil, err
	}
	response, err := client.remote.Announcement(ctx, &chatroomrpc.AnnouncementRequest{Chatroom: chatroom})
	if err != nil {
		return nil, err
	}
	if response.GetAnnouncement() == nil {
		return nil, status.Error(codes.Internal, "群公告响应缺少公告资料")
	}
	return response.GetAnnouncement(), nil
}

// QRCode 获取群二维码图片
func (client *Client) QRCode(ctx context.Context, chatroom string) ([]byte, error) {
	if err := fault.Context(ctx, "chatroom.qrcode"); err != nil {
		return nil, err
	}
	response, err := client.remote.QRCode(ctx, &chatroomrpc.QRCodeRequest{Chatroom: chatroom})
	if err != nil {
		return nil, err
	}
	return response.GetImage(), nil
}

// Members 读取完整成员资料列表
func (client *Client) Members(ctx context.Context, chatroom string) ([]*chatroomtype.Member, error) {
	if err := fault.Context(ctx, "chatroom.members"); err != nil {
		return nil, err
	}
	response, err := client.remote.Members(ctx, &chatroomrpc.MembersRequest{Chatroom: chatroom})
	if err != nil {
		return nil, err
	}
	return response.GetMembers(), nil
}

// AddMembers 发起添加成员请求
func (client *Client) AddMembers(ctx context.Context, chatroom string, usernames []string) error {
	if err := fault.Context(ctx, "chatroom.add_members"); err != nil {
		return err
	}
	_, err := client.remote.AddMembers(ctx, &chatroomrpc.AddMembersRequest{Chatroom: chatroom, Usernames: usernames})
	return err
}

// RemoveMembers 移除指定群成员
func (client *Client) RemoveMembers(ctx context.Context, chatroom string, usernames []string) error {
	if err := fault.Context(ctx, "chatroom.remove_members"); err != nil {
		return err
	}
	_, err := client.remote.RemoveMembers(ctx, &chatroomrpc.RemoveMembersRequest{Chatroom: chatroom, Usernames: usernames})
	return err
}

// AddAdmins 设置指定成员为管理员
func (client *Client) AddAdmins(ctx context.Context, chatroom string, usernames []string) error {
	if err := fault.Context(ctx, "chatroom.add_admins"); err != nil {
		return err
	}
	_, err := client.remote.AddAdmins(ctx, &chatroomrpc.AddAdminsRequest{Chatroom: chatroom, Usernames: usernames})
	return err
}

// RemoveAdmins 取消指定成员的管理员身份
func (client *Client) RemoveAdmins(ctx context.Context, chatroom string, usernames []string) error {
	if err := fault.Context(ctx, "chatroom.remove_admins"); err != nil {
		return err
	}
	_, err := client.remote.RemoveAdmins(ctx, &chatroomrpc.RemoveAdminsRequest{Chatroom: chatroom, Usernames: usernames})
	return err
}

// TransferOwner 转让群主身份
func (client *Client) TransferOwner(ctx context.Context, chatroom, username string) error {
	if err := fault.Context(ctx, "chatroom.transfer_owner"); err != nil {
		return err
	}
	_, err := client.remote.TransferOwner(ctx, &chatroomrpc.TransferOwnerRequest{Chatroom: chatroom, Username: username})
	return err
}

// SetName 设置群名
func (client *Client) SetName(ctx context.Context, chatroom, name string) error {
	if err := fault.Context(ctx, "chatroom.set_name"); err != nil {
		return err
	}
	_, err := client.remote.SetName(ctx, &chatroomrpc.SetNameRequest{Chatroom: chatroom, Name: name})
	return err
}

// SetRemark 设置或清除本人对群的备注
func (client *Client) SetRemark(ctx context.Context, chatroom, remark string) error {
	if err := fault.Context(ctx, "chatroom.set_remark"); err != nil {
		return err
	}
	_, err := client.remote.SetRemark(ctx, &chatroomrpc.SetRemarkRequest{Chatroom: chatroom, Remark: &remark})
	return err
}

// SetAnnouncement 发布或清除群公告
func (client *Client) SetAnnouncement(ctx context.Context, chatroom, content string) error {
	if err := fault.Context(ctx, "chatroom.set_announcement"); err != nil {
		return err
	}
	_, err := client.remote.SetAnnouncement(ctx, &chatroomrpc.SetAnnouncementRequest{Chatroom: chatroom, Content: &content})
	return err
}

// SetDisplayName 设置或清除本人群昵称
func (client *Client) SetDisplayName(ctx context.Context, chatroom, displayName string) error {
	if err := fault.Context(ctx, "chatroom.set_display_name"); err != nil {
		return err
	}
	_, err := client.remote.SetDisplayName(ctx, &chatroomrpc.SetDisplayNameRequest{Chatroom: chatroom, DisplayName: &displayName})
	return err
}

// Save 保存群到通讯录或取消保存
func (client *Client) Save(ctx context.Context, chatroom string, enabled bool) error {
	if err := fault.Context(ctx, "chatroom.save"); err != nil {
		return err
	}
	_, err := client.remote.Save(ctx, &chatroomrpc.SaveRequest{Chatroom: chatroom, Enabled: &enabled})
	return err
}

// Quit 退出群聊
func (client *Client) Quit(ctx context.Context, chatroom string) error {
	if err := fault.Context(ctx, "chatroom.quit"); err != nil {
		return err
	}
	_, err := client.remote.Quit(ctx, &chatroomrpc.QuitRequest{Chatroom: chatroom})
	return err
}
