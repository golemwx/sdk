package chatroom

import (
	"context"
	"strings"

	chatroomability "github.com/golemwx/sdk/business/chatroom"
	chatroomrpc "github.com/golemwx/sdk/internal/rpc/chatroom"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将群聊业务交给 frame
type server struct {
	chatroomrpc.UnimplementedServiceServer                         // 服务基础实现
	implementation                         chatroomability.Ability // frame 业务实现
}

// Register 注册已提供的群聊业务实现
func Register(target *grpc.Server, implementation chatroomability.Ability) {
	if implementation != nil {
		chatroomrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// Create 校验初始成员并创建群
func (server *server) Create(ctx context.Context, request *chatroomrpc.CreateRequest) (*chatroomrpc.CreateResponse, error) {
	if err := validateUsernames(request.GetUsernames()); err != nil {
		return nil, err
	}
	result, err := server.implementation.Create(ctx, request.GetUsernames())
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(result.GetChatroom().GetUsername()) == "" {
		return nil, status.Error(codes.Internal, "创建群结果未确认：缺少群标识")
	}
	return &chatroomrpc.CreateResponse{Result: result}, nil
}

// Info 校验群标识并读取群资料
func (server *server) Info(ctx context.Context, request *chatroomrpc.InfoRequest) (*chatroomrpc.InfoResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	chatroom, err := server.implementation.Info(ctx, request.GetChatroom())
	if err != nil {
		return nil, err
	}
	if chatroom == nil || chatroom.GetUsername() == "" {
		return nil, status.Error(codes.Internal, "群信息缺少群标识")
	}
	return &chatroomrpc.InfoResponse{Chatroom: chatroom}, nil
}

// Announcement 校验群标识并读取群公告
func (server *server) Announcement(ctx context.Context, request *chatroomrpc.AnnouncementRequest) (*chatroomrpc.AnnouncementResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	announcement, err := server.implementation.Announcement(ctx, request.GetChatroom())
	if err != nil {
		return nil, err
	}
	if announcement == nil {
		return nil, status.Error(codes.Internal, "群公告资料不能为空")
	}
	return &chatroomrpc.AnnouncementResponse{Announcement: announcement}, nil
}

// QRCode 校验群标识并获取群二维码
func (server *server) QRCode(ctx context.Context, request *chatroomrpc.QRCodeRequest) (*chatroomrpc.QRCodeResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	image, err := server.implementation.QRCode(ctx, request.GetChatroom())
	if err != nil {
		return nil, err
	}
	if len(image) == 0 {
		return nil, status.Error(codes.Internal, "群二维码图片不能为空")
	}
	return &chatroomrpc.QRCodeResponse{Image: image}, nil
}

// Members 校验群标识并查询成员
func (server *server) Members(ctx context.Context, request *chatroomrpc.MembersRequest) (*chatroomrpc.MembersResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	members, err := server.implementation.Members(ctx, request.GetChatroom())
	if err != nil {
		return nil, err
	}
	return &chatroomrpc.MembersResponse{Members: members}, nil
}

// AddMembers 校验群和用户名后发起加入请求
func (server *server) AddMembers(ctx context.Context, request *chatroomrpc.AddMembersRequest) (*chatroomrpc.AddMembersResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if err := validateUsernames(request.GetUsernames()); err != nil {
		return nil, err
	}
	return &chatroomrpc.AddMembersResponse{}, server.implementation.AddMembers(ctx, request.GetChatroom(), request.GetUsernames())
}

// RemoveMembers 校验群和用户名后移除成员
func (server *server) RemoveMembers(ctx context.Context, request *chatroomrpc.RemoveMembersRequest) (*chatroomrpc.RemoveMembersResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if err := validateUsernames(request.GetUsernames()); err != nil {
		return nil, err
	}
	return &chatroomrpc.RemoveMembersResponse{}, server.implementation.RemoveMembers(ctx, request.GetChatroom(), request.GetUsernames())
}

// AddAdmins 校验群和用户名后设置管理员
func (server *server) AddAdmins(ctx context.Context, request *chatroomrpc.AddAdminsRequest) (*chatroomrpc.AddAdminsResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if err := validateUsernames(request.GetUsernames()); err != nil {
		return nil, err
	}
	return &chatroomrpc.AddAdminsResponse{}, server.implementation.AddAdmins(ctx, request.GetChatroom(), request.GetUsernames())
}

// RemoveAdmins 校验群和用户名后取消管理员身份
func (server *server) RemoveAdmins(ctx context.Context, request *chatroomrpc.RemoveAdminsRequest) (*chatroomrpc.RemoveAdminsResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if err := validateUsernames(request.GetUsernames()); err != nil {
		return nil, err
	}
	return &chatroomrpc.RemoveAdminsResponse{}, server.implementation.RemoveAdmins(ctx, request.GetChatroom(), request.GetUsernames())
}

// TransferOwner 校验目标成员后转让群主
func (server *server) TransferOwner(ctx context.Context, request *chatroomrpc.TransferOwnerRequest) (*chatroomrpc.TransferOwnerResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.GetUsername()) == "" {
		return nil, status.Error(codes.InvalidArgument, "新群主用户名不能为空")
	}
	return &chatroomrpc.TransferOwnerResponse{}, server.implementation.TransferOwner(ctx, request.GetChatroom(), request.GetUsername())
}

// SetName 校验非空白群名后修改名称
func (server *server) SetName(ctx context.Context, request *chatroomrpc.SetNameRequest) (*chatroomrpc.SetNameResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if strings.TrimSpace(request.GetName()) == "" {
		return nil, status.Error(codes.InvalidArgument, "群名不能为空或空白")
	}
	return &chatroomrpc.SetNameResponse{}, server.implementation.SetName(ctx, request.GetChatroom(), request.GetName())
}

// SetRemark 校验备注 presence 后设置或清除备注
func (server *server) SetRemark(ctx context.Context, request *chatroomrpc.SetRemarkRequest) (*chatroomrpc.SetRemarkResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if request.Remark == nil {
		return nil, status.Error(codes.InvalidArgument, "群备注参数必须提供")
	}
	return &chatroomrpc.SetRemarkResponse{}, server.implementation.SetRemark(ctx, request.GetChatroom(), request.GetRemark())
}

// SetAnnouncement 校验公告 presence 后发布或清除公告
func (server *server) SetAnnouncement(ctx context.Context, request *chatroomrpc.SetAnnouncementRequest) (*chatroomrpc.SetAnnouncementResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if request.Content == nil {
		return nil, status.Error(codes.InvalidArgument, "群公告参数必须提供")
	}
	return &chatroomrpc.SetAnnouncementResponse{}, server.implementation.SetAnnouncement(ctx, request.GetChatroom(), request.GetContent())
}

// SetDisplayName 校验群昵称 presence 后设置或清除本人群昵称
func (server *server) SetDisplayName(ctx context.Context, request *chatroomrpc.SetDisplayNameRequest) (*chatroomrpc.SetDisplayNameResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if request.DisplayName == nil {
		return nil, status.Error(codes.InvalidArgument, "群昵称参数必须提供")
	}
	return &chatroomrpc.SetDisplayNameResponse{}, server.implementation.SetDisplayName(ctx, request.GetChatroom(), request.GetDisplayName())
}

// Save 校验保存状态是否提供后修改群保存状态
func (server *server) Save(ctx context.Context, request *chatroomrpc.SaveRequest) (*chatroomrpc.SaveResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	if request.Enabled == nil {
		return nil, status.Error(codes.InvalidArgument, "保存状态参数必须提供")
	}
	return &chatroomrpc.SaveResponse{}, server.implementation.Save(ctx, request.GetChatroom(), request.GetEnabled())
}

// Quit 校验群标识后退出群聊
func (server *server) Quit(ctx context.Context, request *chatroomrpc.QuitRequest) (*chatroomrpc.QuitResponse, error) {
	if err := validateChatroom(request.GetChatroom()); err != nil {
		return nil, err
	}
	return &chatroomrpc.QuitResponse{}, server.implementation.Quit(ctx, request.GetChatroom())
}

// validateChatroom 检查群标识
func validateChatroom(chatroom string) error {
	if strings.TrimSpace(chatroom) == "" {
		return status.Error(codes.InvalidArgument, "群标识不能为空")
	}
	return nil
}

// validateUsernames 检查用户名列表
func validateUsernames(usernames []string) error {
	if len(usernames) == 0 {
		return status.Error(codes.InvalidArgument, "用户名列表不能为空")
	}
	for _, username := range usernames {
		if strings.TrimSpace(username) == "" {
			return status.Error(codes.InvalidArgument, "用户名不能为空")
		}
	}
	return nil
}
