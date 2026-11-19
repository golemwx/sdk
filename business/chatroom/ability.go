// Package chatroom 声明群聊业务能力
package chatroom

import (
	"context"

	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
)

// Ability 群组能力接口
type Ability interface {
	// Create 创建群。群已确认创建时，即使部分成员失败或结果未知也返回结果且不返回 error
	Create(ctx context.Context, usernames []string) (*chatroomtype.CreateResult, error)
	// Info 读取群联系人资料快照
	Info(ctx context.Context, chatroom string) (*contacttype.Contact, error)
	// Announcement 读取公告正文、发布者和发布时间
	Announcement(ctx context.Context, chatroom string) (*chatroomtype.Announcement, error)
	// QRCode 获取用于展示或分享的群二维码图片
	QRCode(ctx context.Context, chatroom string) ([]byte, error)
	// Members 获取群成员列表
	Members(ctx context.Context, chatroom string) ([]*chatroomtype.Member, error)
	// AddMembers 发起加入请求，由 frame 选择直接添加或邀请
	AddMembers(ctx context.Context, chatroom string, usernames []string) error
	// RemoveMembers 移除指定群成员
	RemoveMembers(ctx context.Context, chatroom string, usernames []string) error
	// AddAdmins 设置指定群成员为管理员
	AddAdmins(ctx context.Context, chatroom string, usernames []string) error
	// RemoveAdmins 取消指定群成员的管理员身份
	RemoveAdmins(ctx context.Context, chatroom string, usernames []string) error
	// TransferOwner 将群主身份转让给指定成员
	TransferOwner(ctx context.Context, chatroom, username string) error
	// SetName 设置非空白群名
	SetName(ctx context.Context, chatroom, name string) error
	// SetRemark 设置当前账号对群的备注，空字符串表示清除
	SetRemark(ctx context.Context, chatroom, remark string) error
	// SetAnnouncement 发布公告，空字符串表示清除
	SetAnnouncement(ctx context.Context, chatroom, content string) error
	// SetDisplayName 设置本人群昵称，空字符串表示清除
	SetDisplayName(ctx context.Context, chatroom, displayName string) error
	// Save 保存群到通讯录或取消保存
	Save(ctx context.Context, chatroom string, enabled bool) error
	// Quit 退出群聊
	Quit(ctx context.Context, chatroom string) error
}
