package frame_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golemwx/sdk/frame"
	"github.com/golemwx/sdk/topic"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	commandtype "github.com/golemwx/sdk/types/command"
	contacttype "github.com/golemwx/sdk/types/contact"
	eventtype "github.com/golemwx/sdk/types/event"
	messagetype "github.com/golemwx/sdk/types/message"
	systemtype "github.com/golemwx/sdk/types/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// messageRecorder 接收通过完整 RPC 栈到达的消息
type messageRecorder struct {
	values chan string // 收到的消息内容
	events chan string // 可选的插件事件回报原文
}

// Send 接收插件发送的公共消息
func (recorder *messageRecorder) Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error) {
	if pat := message.GetPat(); pat != nil {
		select {
		case recorder.values <- "pat:" + message.GetReceiver().GetUsername() + ":" + pat.To:
			return &messagetype.Receipt{ID: 18446744073709551615, Receiver: message.GetReceiver().GetUsername()}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	select {
	case recorder.values <- message.Content:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if recorder.events != nil && message.Raw != "" {
		select {
		case recorder.events <- message.Raw:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &messagetype.Receipt{ID: 42}, nil
}

// Revoke 提供反向消息能力的完整实现
func (recorder *messageRecorder) Revoke(ctx context.Context, receiver string, id uint64) error {
	return nil
}

// buildExternalPlugin 在独立 module path 中构建只使用公开 SDK 的插件
func buildExternalPlugin(test *testing.T) (string, string) {
	return buildNamedExternalPlugin(test, "external-fixture", "1")
}

// buildNamedExternalPlugin 在编译阶段指定身份，不传入插件运行参数
func buildNamedExternalPlugin(test *testing.T, id, priority string) (string, string) {
	test.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		test.Fatal(err)
	}
	directory := test.TempDir()
	source, err := os.ReadFile("testdata/plugin/main.go")
	if err != nil {
		test.Fatal(err)
	}
	module := "module example.com/consumer\n\ngo 1.27.3\n\nrequire github.com/golemwx/sdk v0.0.0\n\nreplace github.com/golemwx/sdk => " + filepath.ToSlash(root) + "\n"
	for name, data := range map[string][]byte{"go.mod": []byte(module), "main.go": source,
		"frame.go": []byte("package main\nimport \"github.com/golemwx/sdk/frame\"\nvar _ = frame.Open\n")} {
		if err := os.WriteFile(filepath.Join(directory, name), data, 0o600); err != nil {
			test.Fatal(err)
		}
	}
	binary := filepath.Join(directory, "plugin")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	command := exec.Command("go", "build", "-mod=mod", "-ldflags", "-X main.fixtureID="+id+" -X main.fixturePriority="+priority, "-o", binary, ".")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	if output, err := command.CombinedOutput(); err != nil {
		test.Fatalf("独立消费模块构建失败：%v\n%s", err, output)
	}
	return binary, directory
}

// expectMessages 使用通知而不是 sleep 验证生命周期和 RPC 顺序
func expectMessages(test *testing.T, recorder *messageRecorder, want ...string) {
	test.Helper()
	actual := make([]string, 0, len(want))
	for range want {
		select {
		case value := <-recorder.values:
			actual = append(actual, value)
		case <-time.After(10 * time.Second):
			test.Fatalf("等待消息超时：已有 %v，期望 %v", actual, want)
		}
	}
	if !reflect.DeepEqual(actual, want) {
		test.Fatalf("消息 %v，期望 %v", actual, want)
	}
}

// expectEventReports 验证观察和消费回调实际收到的事件，各自完整保留共同字段与载荷
func expectEventReports(ctx context.Context, test *testing.T, recorder *messageRecorder, want *eventtype.Event) {
	test.Helper()
	for _, mode := range []string{"观察", "消费"} {
		select {
		case raw := <-recorder.events:
			actual := &eventtype.Event{}
			if err := protojson.Unmarshal([]byte(raw), actual); err != nil {
				test.Fatalf("%s回报不是合法事件：%v", mode, err)
			}
			if !proto.Equal(actual, want) {
				test.Fatalf("%s回调丢失事件数据：收到 %v，期望 %v", mode, actual, want)
			}
		case <-ctx.Done():
			test.Fatalf("等待%s事件回报失败：%v", mode, ctx.Err())
		}
	}
}

// TestClientLifecycle 通过真实子进程验证公开 API、双向 RPC 和命令配置重载
func TestClientLifecycle(test *testing.T) {
	binary, directory := buildExternalPlugin(test)
	workingDirectory := test.TempDir()
	test.Chdir(workingDirectory)
	binaryData, err := os.ReadFile(binary)
	if err != nil {
		test.Fatal(err)
	}
	relativeBinary := filepath.Base(binary)
	if err := os.WriteFile(filepath.Join(workingDirectory, relativeBinary), binaryData, 0o700); err != nil {
		test.Fatal(err)
	}
	recorder := &messageRecorder{values: make(chan string, 32), events: make(chan string, 2)}
	saved, applied := make(chan []byte, 1), make(chan error, 1)
	var failPause atomic.Bool
	services, err := frame.NewServices(recorder)
	if err != nil {
		test.Fatal(err)
	}
	callbacks := frame.Callbacks{
		SaveConfig: func(ctx context.Context, data []byte) error { saved <- data; return nil },
		BeforeApply: func(ctx context.Context) error {
			if failPause.Load() {
				return status.Error(codes.FailedPrecondition, "模拟路由暂停失败")
			}
			return nil
		},
		AfterApply: func(err error) { applied <- err }}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := frame.Open(ctx, relativeBinary, services, callbacks)
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if _, err := os.Stat(filepath.Join(workingDirectory, ".run", "plugin-external-fixture.lock")); err != nil {
		test.Fatalf("插件锁必须位于 frame 工作目录：%v", err)
	}
	descriptor, err := client.Describe(ctx)
	if err != nil || !descriptor.GetHasConfig() || len(descriptor.GetSubscriptions()) != 10 || len(descriptor.GetCommands().GetRoots()) != 5 {
		test.Fatalf("公开描述不完整：%v %v", descriptor, err)
	}
	if err := client.Initialize(ctx); err != nil {
		test.Fatal(err)
	}
	if _, err := client.CheckConfig(ctx, descriptor.DefaultConfig); err == nil {
		test.Fatal("初始默认模板缺失必填值时不能通过校验")
	}
	initial := []byte("token='valid'\nprefix='old'")
	if changed, err := client.CheckConfig(ctx, initial); err != nil || !changed {
		test.Fatalf("初始校验失败：%v %v", changed, err)
	}
	for _, operation := range []func() error{
		func() error { return client.ApplyConfig(ctx, initial) },
		func() error { return client.Load(ctx) },
		func() error { return client.Enable(ctx) },
	} {
		if err := operation(); err != nil {
			test.Fatal(err)
		}
	}
	expectMessages(test, recorder, "load:old", "enable:old")
	event := &eventtype.Event{Topic: "message"}
	if err := client.Observe(ctx, event); err != nil {
		test.Fatal(err)
	}
	if handled, err := client.Consume(ctx, event); err != nil || !handled {
		test.Fatalf("消费者结果无效：%v %v", handled, err)
	}
	expectMessages(test, recorder, "observe:old", "consume:old")
	expectEventReports(ctx, test, recorder, event)
	// 新载荷通过真实插件进程进入两种回调，Stop 消费结果不会关闭插件入口
	for index, event := range []*eventtype.Event{
		{Topic: topic.MessageText, Data: &eventtype.Event_Message{Message: &messagetype.Message{Content: "hello"}}},
		{Topic: topic.MessageImage, Data: &eventtype.Event_Message{Message: &messagetype.Message{
			ID: 18446744073709551615, Type: &messagetype.Type{Code: 3, Topic: topic.MessageImage},
			Sender: &contacttype.Contact{Username: "room"},
			Quote: &messagetype.Message{
				ID:      18446744073709551614,
				Type:    &messagetype.Type{Code: 1, Desc: "文本", Topic: topic.MessageText, Direction: messagetype.DirectionMutual},
				Sender:  &contacttype.Contact{Username: "other-room", Nickname: "其他群"},
				Member:  &chatroomtype.Member{Chatroom: "other-room", Username: "other-member", DisplayName: "其他成员"},
				Content: "被引用的文本", Raw: "<msg>被引用的文本</msg>",
				Timestamp: timestamppb.New(time.Unix(1700000000, 0)),
				Data:      &messagetype.Message_Text{Text: &messagetype.Text{Content: "被引用的文本"}},
			},
			Data: &messagetype.Message_Image{Image: &messagetype.Image{Media: &messagetype.Media{FileID: "image-id"}}},
		}}},
		{Topic: topic.SystemLogin, Data: &eventtype.Event_SystemLogin{SystemLogin: &systemtype.Login{
			QRCode: []byte{0xff, 0xd8, 0x00, 0x80, 0xfe, 0xff, 0xd9}, QRCodeURL: "https://example.com/login/qr",
		}}},
		{Topic: topic.SystemStop, Data: &eventtype.Event_SystemStop{SystemStop: &systemtype.Stop{}}},
		{Topic: topic.ContactUpdated, Data: &eventtype.Event_ContactUpdated{ContactUpdated: &contacttype.Updated{
			Before:        &contacttype.Contact{Username: "alice", Nickname: "旧昵称"},
			After:         &contacttype.Contact{Username: "alice", Nickname: "新昵称"},
			ChangedFields: &fieldmaskpb.FieldMask{Paths: []string{"nickname"}},
		}}},
		{Topic: topic.ChatroomMemberJoined, Data: &eventtype.Event_ChatroomMemberJoined{ChatroomMemberJoined: &chatroomtype.MemberJoined{
			Chatroom: "room", Member: &chatroomtype.Member{Username: "alice", Ticket: "friend-ticket"},
			Operator: proto.String("inviter"), SourceMessageID: proto.Uint64(18446744073709551615),
		}}},
		{Topic: topic.MessageRevoked, Data: &eventtype.Event_Message{Message: &messagetype.Message{
			ID: 8, Data: &messagetype.Message_System{System: &messagetype.System{Data: &messagetype.System_Revoke{
				Revoke: &messagetype.Revoke{Conversation: "room", MessageID: 5651784253545785523},
			}}},
		}}},
		{Topic: topic.MessagePat, Data: &eventtype.Event_Message{Message: &messagetype.Message{Data: &messagetype.Message_Pat{
			Pat: &messagetype.Pat{Conversation: "room", From: "alice", To: "bob"},
		}}}},
	} {
		event.ID = event.Topic + "/" + strconv.Itoa(index)
		event.Timestamp = timestamppb.New(time.Unix(1700000000, 123456789))
		if err := client.Observe(ctx, event); err != nil {
			test.Fatal(err)
		}
		if handled, err := client.Consume(ctx, event); err != nil || !handled {
			test.Fatalf("非文本事件也应进入消费者：%v %v", handled, err)
		}
		if event.GetMessage().GetPat() != nil {
			expectMessages(test, recorder, "observe:old", "pat:room:alice", "consume:old")
		} else {
			expectMessages(test, recorder, "observe:old", "consume:old")
		}
		expectEventReports(ctx, test, recorder, event)
	}
	_, err = client.Command(ctx, &commandtype.Invocation{Raw: "/config new"})
	if status.Code(err) != codes.PermissionDenied {
		test.Fatalf("跨进程管理员范围错误：%v", err)
	}
	if _, err := client.Command(ctx, &commandtype.Invocation{Raw: "/config new", Owner: true}); err != nil {
		test.Fatalf("配置命令必须能退出：%v", err)
	}
	select {
	case err := <-applied:
		if err != nil {
			test.Fatal(err)
		}
	case <-ctx.Done():
		test.Fatal("配置重载等待自身命令，发生死锁")
	}
	if !strings.Contains(string(<-saved), "new") {
		test.Fatal("未保存新配置")
	}
	expectMessages(test, recorder, "disable:old", "unload:old", "load:new", "enable:new")
	if _, err := client.Command(ctx, &commandtype.Invocation{Raw: "/status"}); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "status:new")
	failPause.Store(true)
	if _, err := client.Command(ctx, &commandtype.Invocation{Raw: "/config rejected", Owner: true}); err != nil {
		test.Fatal(err)
	}
	select {
	case err := <-applied:
		if err == nil {
			test.Fatal("暂停失败应报告应用失败")
		}
	case <-ctx.Done():
		test.Fatal(ctx.Err())
	}
	<-saved
	failPause.Store(false)
	if _, err := client.Command(ctx, &commandtype.Invocation{Raw: "/config next", Owner: true}); err != nil {
		test.Fatalf("失败后必须释放配置更新占位：%v", err)
	}
	select {
	case err := <-applied:
		if err != nil {
			test.Fatal(err)
		}
	case <-ctx.Done():
		test.Fatal(ctx.Err())
	}
	<-saved
	expectMessages(test, recorder, "disable:new", "unload:new", "load:next", "enable:next")
	if err := client.ApplyConfig(ctx, []byte("token='valid'\nprefix='fail'")); err == nil {
		test.Fatal("资源加载失败不应报告应用成功")
	}
	expectMessages(test, recorder, "disable:next", "unload:next")
	if _, err := client.Consume(ctx, event); err == nil {
		test.Fatal("资源加载失败后必须关闭业务入口")
	}
	if err := client.ApplyConfig(ctx, []byte("token='valid'\nprefix='restored'")); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "load:restored")
	if err := client.Enable(ctx); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "enable:restored")
	duplicate, err := frame.Open(ctx, binary, services, callbacks)
	if err == nil {
		_ = duplicate.Close()
		test.Fatal("同一插件身份不能启动第二个进程")
	}
	if err := client.Disable(ctx); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "disable:restored")
	if err := client.ApplyConfig(ctx, []byte("token='valid'\nprefix='disabled'")); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "unload:restored", "load:disabled")
	if _, err := client.Consume(ctx, event); err == nil {
		test.Fatal("禁用状态不能因更新配置被自动启用")
	}
	if err := client.Close(); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "unload:disabled")
	if err := os.WriteFile(filepath.Join(directory, "internal.go"), []byte("package main\nimport _ \"github.com/golemwx/sdk/internal/rpc/plugin\"\n"), 0o600); err != nil {
		test.Fatal(err)
	}
	command := exec.Command("go", "build", "-mod=mod", ".")
	command.Dir = directory
	command.Env = append(os.Environ(), "GOWORK=off")
	if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), "not allowed") {
		test.Fatalf("独立模块不应能导入 SDK internal：%v\n%s", err, output)
	}
}

// TestFrameworkAbilities 通过两个真实插件验证租约、跨插件路由和生命周期清理
func TestFrameworkAbilities(test *testing.T) {
	first, _ := buildNamedExternalPlugin(test, "framework-high", "1")
	second, _ := buildNamedExternalPlugin(test, "framework-low", "10")
	recorder := &messageRecorder{values: make(chan string, 64)}
	services, err := frame.NewServices(recorder)
	if err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	clients := make([]*frame.Client, 0, 2)
	for index, binary := range []string{first, second} {
		client, err := frame.Open(ctx, binary, services, frame.Callbacks{})
		if err != nil {
			test.Fatal(err)
		}
		defer func() { _ = client.Close() }()
		prefix := []string{"high", "low"}[index]
		for _, operation := range []func() error{
			func() error { return client.Initialize(ctx) },
			func() error { return client.ApplyConfig(ctx, []byte("token='valid'\nprefix='"+prefix+"'")) },
			func() error { return client.Load(ctx) },
			func() error { return client.Enable(ctx) },
		} {
			if err := operation(); err != nil {
				test.Fatal(err)
			}
		}
		expectMessages(test, recorder, "load:"+prefix, "enable:"+prefix)
		clients = append(clients, client)
	}
	if _, err := clients[1].Command(ctx, &commandtype.Invocation{Raw: "/call hello"}); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "result=high/hello:low")
	if notice, err := clients[1].Command(ctx, &commandtype.Invocation{Raw: "/call"}); err != nil ||
		!strings.Contains(notice, "缺少参数 <text>") || !strings.Contains(notice, "用法: /call <text>") {
		test.Fatalf("外部插件缺少参数时应返回 SDK 帮助：%q, %v", notice, err)
	}
	if notice, err := clients[1].Command(ctx, &commandtype.Invocation{Raw: "/example call"}); err != nil ||
		!strings.Contains(notice, "缺少参数 <text>") || !strings.Contains(notice, "用法: /example call <text>") ||
		!strings.Contains(notice, "调用载荷文本") {
		test.Fatalf("嵌套外部命令缺少参数时应返回 SDK 帮助：%q, %v", notice, err)
	}
	if _, err := clients[0].Command(ctx, &commandtype.Invocation{Raw: "/lease room@chatroom 1s"}); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "acquired:high")
	if services.SessionHolder("room@chatroom") != "framework-high" {
		test.Fatal("租约持有者错误")
	}
	if _, err := clients[1].Command(ctx, &commandtype.Invocation{Raw: "/lease room@chatroom 1h"}); status.Code(err) != codes.AlreadyExists {
		test.Fatalf("重复申请必须返回提示：%v", err)
	}
	for _, member := range []string{"alice", "bob"} {
		event := &eventtype.Event{Topic: "message", Data: &eventtype.Event_Message{Message: &messagetype.Message{Sender: &contacttype.Contact{Username: "room@chatroom"}, Member: &chatroomtype.Member{Username: member}}}}
		if handled, err := clients[1].Consume(ctx, event); err != nil || handled {
			test.Fatalf("租约应在 RPC 前筛掉其他消费者：%v %v", handled, err)
		}
		if err := clients[1].Observe(ctx, event); err != nil {
			test.Fatal(err)
		}
		if handled, err := clients[0].Consume(ctx, event); err != nil || !handled {
			test.Fatalf("群成员应共用一个会话：%v %v", handled, err)
		}
		expectMessages(test, recorder, "observe:low", "consume:high")
	}
	expectMessages(test, recorder, "expired=room@chatroom:high")
	if services.SessionHolder("room@chatroom") != "" {
		test.Fatal("通知时应已释放租约")
	}
	if _, err := clients[0].Command(ctx, &commandtype.Invocation{Raw: "/lease room@chatroom 1h"}); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "acquired:high")
	if err := clients[0].Disable(ctx); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "disable:high")
	if services.SessionHolder("room@chatroom") != "" {
		test.Fatal("禁用必须撤销租约")
	}
	if _, err := clients[1].Command(ctx, &commandtype.Invocation{Raw: "/call hello"}); status.Code(err) != codes.FailedPrecondition {
		test.Fatalf("胜者禁用时不能改投其他插件：%v", err)
	}
	if _, err := clients[1].Command(ctx, &commandtype.Invocation{Raw: "/lease room@chatroom 1h"}); err != nil {
		test.Fatal(err)
	}
	expectMessages(test, recorder, "acquired:low")
	if _, err := clients[1].Consume(ctx, &eventtype.Event{Topic: "message", Data: &eventtype.Event_Message{Message: &messagetype.Message{Content: "crash"}}}); err == nil {
		test.Fatal("进程退出不能返回调用成功")
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for services.SessionHolder("room@chatroom") != "" {
		select {
		case <-ticker.C:
		case <-ctx.Done():
			test.Fatal("进程断连后租约未被撤销")
		}
	}
}
