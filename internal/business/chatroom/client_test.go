package chatroom

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	chatroomability "github.com/golemwx/sdk/business/chatroom"
	chatroomrpc "github.com/golemwx/sdk/internal/rpc/chatroom"
	"github.com/golemwx/sdk/internal/transport"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	contacttype "github.com/golemwx/sdk/types/contact"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// chatroomImplementation 记录 RPC 转发并提供群聊业务结果
type chatroomImplementation struct {
	createResult          *chatroomtype.CreateResult // 可指定的群创建回执
	calls                 []string                   // 收到的业务调用
	remark                string                     // 收到的群备注
	announcement          string                     // 收到的公告正文
	displayName           string                     // 收到的群昵称
	saved                 bool                       // 收到的通讯录保存状态
	chatroom              string                     // 收到的群标识
	usernames             []string                   // 收到的用户名列表
	transferOwnerUsername string                     // 收到的新群主用户名
	name                  string                     // 收到的群名
}

// Create 返回包含成员未确认结果的群创建回执
func (implementation *chatroomImplementation) Create(ctx context.Context, usernames []string) (*chatroomtype.CreateResult, error) {
	implementation.calls = append(implementation.calls, "Create")
	implementation.usernames = usernames
	if implementation.createResult != nil {
		return implementation.createResult, nil
	}
	return &chatroomtype.CreateResult{
		Chatroom:           &contacttype.Contact{Username: "room"},
		FailedMembers:      []string{"failed"},
		UnconfirmedMembers: []string{"unknown"},
	}, nil
}

// TestCreateResultWithoutChatroom 验证缺少新群标识时不会报告创建成功
func TestCreateResultWithoutChatroom(test *testing.T) {
	implementation := &chatroomImplementation{createResult: &chatroomtype.CreateResult{}}
	client, _ := connectChatroomService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if result, err := client.Create(ctx, []string{"member"}); result != nil || status.Code(err) != codes.Internal {
		test.Fatalf("缺少群标识的创建结果不应报告成功：%v %v", result, err)
	}
}

// Info 返回群联系人快照
func (implementation *chatroomImplementation) Info(ctx context.Context, chatroom string) (*contacttype.Contact, error) {
	implementation.calls = append(implementation.calls, "Info")
	implementation.chatroom = chatroom
	return &contacttype.Contact{Username: chatroom, Data: &contacttype.Contact_Chatroom{Chatroom: &contacttype.Chatroom{MemberCount: 2}}}, nil
}

// Announcement 返回公告业务快照
func (implementation *chatroomImplementation) Announcement(ctx context.Context, chatroom string) (*chatroomtype.Announcement, error) {
	implementation.calls = append(implementation.calls, "Announcement")
	implementation.chatroom = chatroom
	return &chatroomtype.Announcement{Content: "公告", Editor: "owner"}, nil
}

// QRCode 返回二维码图片
func (implementation *chatroomImplementation) QRCode(ctx context.Context, chatroom string) ([]byte, error) {
	implementation.calls = append(implementation.calls, "QRCode")
	implementation.chatroom = chatroom
	return []byte("image"), nil
}

// Members 返回群成员业务资料
func (implementation *chatroomImplementation) Members(ctx context.Context, chatroom string) ([]*chatroomtype.Member, error) {
	implementation.calls = append(implementation.calls, "Members")
	implementation.chatroom = chatroom
	return []*chatroomtype.Member{{Username: "member", Ticket: "friend-ticket"}}, nil
}

// AddMembers 记录加入群聊请求
func (implementation *chatroomImplementation) AddMembers(ctx context.Context, chatroom string, usernames []string) error {
	implementation.calls = append(implementation.calls, "AddMembers")
	implementation.chatroom, implementation.usernames = chatroom, usernames
	return nil
}

// RemoveMembers 记录移除成员请求
func (implementation *chatroomImplementation) RemoveMembers(ctx context.Context, chatroom string, usernames []string) error {
	implementation.calls = append(implementation.calls, "RemoveMembers")
	implementation.chatroom, implementation.usernames = chatroom, usernames
	return nil
}

// AddAdmins 记录设置管理员请求
func (implementation *chatroomImplementation) AddAdmins(ctx context.Context, chatroom string, usernames []string) error {
	implementation.calls = append(implementation.calls, "AddAdmins")
	implementation.chatroom, implementation.usernames = chatroom, usernames
	return nil
}

// RemoveAdmins 记录取消管理员请求
func (implementation *chatroomImplementation) RemoveAdmins(ctx context.Context, chatroom string, usernames []string) error {
	implementation.calls = append(implementation.calls, "RemoveAdmins")
	implementation.chatroom, implementation.usernames = chatroom, usernames
	return nil
}

// TransferOwner 记录转让群主请求
func (implementation *chatroomImplementation) TransferOwner(ctx context.Context, chatroom, username string) error {
	implementation.calls = append(implementation.calls, "TransferOwner")
	implementation.chatroom, implementation.transferOwnerUsername = chatroom, username
	return nil
}

// SetName 记录群名设置请求
func (implementation *chatroomImplementation) SetName(ctx context.Context, chatroom, name string) error {
	implementation.calls = append(implementation.calls, "SetName")
	implementation.chatroom, implementation.name = chatroom, name
	return nil
}

// SetRemark 记录群备注设置请求
func (implementation *chatroomImplementation) SetRemark(ctx context.Context, chatroom, remark string) error {
	implementation.calls = append(implementation.calls, "SetRemark")
	implementation.chatroom, implementation.remark = chatroom, remark
	return nil
}

// SetAnnouncement 记录公告设置请求
func (implementation *chatroomImplementation) SetAnnouncement(ctx context.Context, chatroom, content string) error {
	implementation.calls = append(implementation.calls, "SetAnnouncement")
	implementation.chatroom, implementation.announcement = chatroom, content
	return nil
}

// SetDisplayName 记录本人群昵称设置请求
func (implementation *chatroomImplementation) SetDisplayName(ctx context.Context, chatroom, displayName string) error {
	implementation.calls = append(implementation.calls, "SetDisplayName")
	implementation.chatroom, implementation.displayName = chatroom, displayName
	return nil
}

// Save 记录群保存状态修改请求
func (implementation *chatroomImplementation) Save(ctx context.Context, chatroom string, enabled bool) error {
	implementation.calls = append(implementation.calls, "Save")
	implementation.chatroom, implementation.saved = chatroom, enabled
	return nil
}

// Quit 记录退出群聊请求
func (implementation *chatroomImplementation) Quit(ctx context.Context, chatroom string) error {
	implementation.calls = append(implementation.calls, "Quit")
	implementation.chatroom = chatroom
	return nil
}

// connectChatroomService 建立经过真实编解码和错误拦截器的内存连接
func connectChatroomService(test *testing.T, implementation chatroomability.Ability) (*Client, chatroomrpc.ServiceClient) {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///chatroom-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		server.Stop()
		_ = listener.Close()
		<-done
		test.Fatal(err)
	}
	test.Cleanup(func() {
		_ = connection.Close()
		server.Stop()
		_ = listener.Close()
		<-done
	})
	return NewClient(connection), chatroomrpc.NewServiceClient(connection)
}

// TestChatroomServiceBoundary 验证业务 RPC 转发、结果与 presence 语义
func TestChatroomServiceBoundary(test *testing.T) {
	implementation := &chatroomImplementation{remark: "备注", announcement: "公告", displayName: "昵称", saved: true}
	client, remote := connectChatroomService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	result, err := client.Create(ctx, []string{"member", "failed", "unknown"})
	if err != nil || result.GetChatroom().GetUsername() != "room" || !reflect.DeepEqual(result.GetFailedMembers(), []string{"failed"}) || !reflect.DeepEqual(result.GetUnconfirmedMembers(), []string{"unknown"}) {
		test.Fatalf("创建结果未完整传递：%v %v", result, err)
	}
	info, err := client.Info(ctx, "room")
	if err != nil || info.GetChatroom().GetMemberCount() != 2 {
		test.Fatalf("群联系人快照未传递：%v %v", info, err)
	}
	announcement, err := client.Announcement(ctx, "room")
	if err != nil || announcement.GetContent() != "公告" {
		test.Fatalf("公告快照未传递：%v %v", announcement, err)
	}
	image, err := client.QRCode(ctx, "room")
	if err != nil || string(image) != "image" {
		test.Fatalf("二维码未传递：%q %v", image, err)
	}
	members, err := client.Members(ctx, "room")
	if err != nil || len(members) != 1 || members[0].GetUsername() != "member" || members[0].GetTicket() != "friend-ticket" {
		test.Fatalf("成员列表未传递：%v %v", members, err)
	}

	if err := client.AddMembers(ctx, "room", []string{"member"}); err != nil {
		test.Fatal(err)
	}
	if err := client.RemoveMembers(ctx, "room", []string{"member"}); err != nil {
		test.Fatal(err)
	}
	if err := client.AddAdmins(ctx, "room", []string{"member"}); err != nil {
		test.Fatal(err)
	}
	if err := client.RemoveAdmins(ctx, "room", []string{"member"}); err != nil {
		test.Fatal(err)
	}
	if err := client.TransferOwner(ctx, "room", "member"); err != nil {
		test.Fatal(err)
	}
	if err := client.SetName(ctx, "room", "群名"); err != nil {
		test.Fatal(err)
	}
	if err := client.SetRemark(ctx, "room", ""); err != nil {
		test.Fatal(err)
	}
	if err := client.SetAnnouncement(ctx, "room", ""); err != nil {
		test.Fatal(err)
	}
	if err := client.SetDisplayName(ctx, "room", ""); err != nil {
		test.Fatal(err)
	}
	if err := client.Save(ctx, "room", false); err != nil {
		test.Fatal(err)
	}
	if err := client.Quit(ctx, "room"); err != nil {
		test.Fatal(err)
	}

	if implementation.remark != "" || implementation.announcement != "" || implementation.displayName != "" || implementation.saved {
		test.Fatalf("显式空值或 false 未传递：%+v", implementation)
	}
	if !reflect.DeepEqual(implementation.calls, []string{
		"Create", "Info", "Announcement", "QRCode", "Members", "AddMembers", "RemoveMembers", "AddAdmins", "RemoveAdmins", "TransferOwner", "SetName", "SetRemark", "SetAnnouncement", "SetDisplayName", "Save", "Quit",
	}) {
		test.Fatalf("业务方法转发不完整：%v", implementation.calls)
	}

	callCount := len(implementation.calls)
	if _, err := client.Create(ctx, nil); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("空初始成员列表应被拒绝：%v", err)
	}
	if _, err := client.Info(ctx, ""); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("空群标识应被拒绝：%v", err)
	}
	if err := client.SetName(ctx, "room", " \t"); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("空白群名应被拒绝：%v", err)
	}
	if _, err := remote.SetRemark(ctx, &chatroomrpc.SetRemarkRequest{Chatroom: "room"}); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("缺少备注字段 presence 应被拒绝：%v", err)
	}
	if _, err := remote.SetAnnouncement(ctx, &chatroomrpc.SetAnnouncementRequest{Chatroom: "room"}); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("缺少公告字段 presence 应被拒绝：%v", err)
	}
	if _, err := remote.SetDisplayName(ctx, &chatroomrpc.SetDisplayNameRequest{Chatroom: "room"}); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("缺少群昵称字段 presence 应被拒绝：%v", err)
	}
	if _, err := remote.Save(ctx, &chatroomrpc.SaveRequest{Chatroom: "room"}); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("缺少保存状态字段 presence 应被拒绝：%v", err)
	}
	if len(implementation.calls) != callCount {
		test.Fatalf("无效请求不应调用业务实现：%v", implementation.calls[callCount:])
	}
}

// TestChatroomClientContext 验证群聊客户端保留上下文取消语义
func TestChatroomClientContext(test *testing.T) {
	client := &Client{}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Info(canceled, "room"); status.Code(err) != codes.Canceled {
		test.Fatalf("取消语义丢失：%v", err)
	}
}
