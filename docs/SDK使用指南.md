# SDK 使用指南

本文依据当前 `go.mod` 和已实现代码编写，面向插件作者与 frame 接入方。SDK 模块路径为 `github.com/golemwx/sdk`，Go 版本要求为 `1.27.3`。源码接入与最小插件见 [README.md](../README.md)。

2026-12-02 本轮消息与收藏校验边界修复仍在 SDK 工作树中，不能将 README 固定的已推送基线 `v0.0.0-20261201145955-d240294dd3c6` 视为已包含这些修复。

## 1. 公开包与职责

| 包 | 当前主要公开入口 |
| --- | --- |
| `plugin` | `Plugin`、`Lifecycle`、`EnableLifecycle`、`Subscriber`、`Observer`、`Consumer`、`CommandProvider`、`CapabilityProvider`、`LeaseExpirationHandler`、`Config[T]`、`NewConfig`、`Serve` |
| `frame` | `Services`、`NewServices`、`Callbacks`、`Open`、`Client`、`AcquireInstanceLock`；提供初始化、配置、生命周期、事件、命令、能力调用、到期通知与关闭入口 |
| `business/message` | `Ability.Send(ctx, *types/message.Message) (*types/message.Receipt, error)`；`Revoke(ctx, receiver, id uint64) error`；消息类型变量 |
| `business/cdn` | 上传聊天/记录媒体与朋友圈媒体，并流式下载图片、视频封面、视频和文件 |
| `business/contact` | `Ability.Get`、`List`、`SetRemark`、`Search`、`BlacklistAdd`、`BlacklistRemove`、`Delete`、`GetOwner` |
| `business/chatroom` | 群资料、成员与公告查询，成员管理和群设置 |
| `business/favorite` | 收藏空间查询、内容同步与管理 |
| `business/label` | 联系人标签查询与管理 |
| `business/miniapp` | 小程序登录、数据、手机号、头像与授权 |
| `business/moments` | 朋友圈查询、发布、评论、操作与同步 |
| `business/official` | 公众号关注、授权与文章操作 |
| `business/payment` | 银行卡、收款与红包操作 |
| `business/user` | 当前账号资料、安全、二维码与运动上报 |
| `session` | `Ability.Acquire(ctx, target, ttl)`、`Renew(ctx, id, ttl)` 返回 `(*types/session.Lease, error)`；`Release(ctx, id) error` |
| `capability` | `Ability.Call(ctx, *types/capability.Request) (*types/capability.Result, error)`；`MaxPayloadBytes` |
| `types/plugin` | `Metadata`、`Descriptor`、`Subscription`、`SubscribeMode` |
| `types/event` | `Event`，统一封装消息、机器人系统、联系人和群事件 |
| `types/system` | `Start`、`Login`、`LoggedIn`、`Ready`、`Logout`、`Stop`、`LogoutReason` |
| `types/command` | `Spec`、`Node`、`Argument`、`Scope`、`Invocation` |
| `types/message` | `Message`、`Receipt`、`Type`、`Direction` 及消息正文、媒体类型 |
| `types/cdn` | 聊天/记录与朋友圈上传元数据、上传结果及下载媒体参数 |
| `types/contact` | `Contact` 及联系人类型数据；`Added`、`Updated`、`Removed` 事件载荷 |
| `types/chatroom` | `Member`、`MemberRole`、`Announcement`；群入退群、资料、成员和公告事件载荷 |
| `types/favorite`、`types/label`、`types/miniapp`、`types/moments`、`types/official`、`types/payment`、`types/user` | 对应业务域的公共请求与结果数据 |
| `types/session` | `Lease`，包含 `ID`、`Target`、`ExpiresAt` |
| `types/capability` | `Spec`、`Request`、`Result` |
| `topic` | `MessageAll`、`MessageText`、`SystemStart`、`ContactUpdated`、`ChatroomMemberJoined` 等主题常量及 `Match` |

表中的 `types/...` 是包路径说明，不是 Go 表达式；代码中应导入具体包并按需设置别名，例如 `messagetype "github.com/golemwx/sdk/types/message"`。`types/base` 当前没有可供业务使用的消息声明。

插件声明所需能力，frame 实现对应的 `business/*` 接口，再由 SDK 在初始化阶段注入。插件和 frame 接入代码均不需要导入 `internal`，也不依赖 golem-core 的接口、常量或类型。

本轮涉及的消息和收藏业务参数由下游 Core 校验，SDK/RPC 保留必要结构检查并透传参数及下游错误；配置与命令的 `validate` 标签仍由 SDK 执行。

收藏能力同样透传收藏 ID、分享会话与 ID、CDN 资源 ID/MD5 和空集合等业务值，由下游 Core 实现决定其校验和状态错误。SDK 仍会检查返回值等 RPC 契约，例如下游不得以 nil 结果冒充成功。

公开业务能力严格对应 frame 已使用的 Core 业务接口。`login`、`sync`、`report` 属于 frame 生命周期或内部链路，不声明为插件能力；`about`、`keeper`、`verify` 等 Core 内部服务同样不对外声明。收藏与朋友圈能力中的 `Sync` 是各自业务域的分页查询方法，不是独立的 `sync` 服务。

`session` 和 `capability` 已提供可注入的公共接口，由共享 `frame.Services` 管理租约与全局能力路由，无需 frame 逐个提供这两类业务实现。跨进程错误直接使用 `google.golang.org/grpc/codes` 和 `status`，不使用另一套 SDK 错误分类。

## 2. 插件声明与生命周期

传给 `plugin.Serve(instance Plugin) error` 的对象必须是非空结构体指针，必须实现 `Metadata() *plugintype.Metadata`。ID 必须是 1～64 字节的 ASCII 字母、数字、`-` 或 `_`。元数据、订阅、命令描述、能力清单和默认配置在启动检查时固定，之后 `Describe` 返回独立副本。

| 可选接口 | 方法签名 | 使用场景 |
| --- | --- | --- |
| `Lifecycle` | `OnLoad(context.Context) error`、`OnUnload(context.Context) error` | 创建与释放加载期资源 |
| `EnableLifecycle` | `OnEnable(context.Context) error`、`OnDisable(context.Context) error` | 启停后台工作 |
| `Subscriber` | `Subscriptions() []*plugintype.Subscription` | 声明具体或层级主题和投递模式 |
| `Observer` | `OnObserve(context.Context, *eventtype.Event)` | 接收独立观察投递 |
| `Consumer` | `OnConsume(context.Context, *eventtype.Event) bool` | 报告是否成功处理事件 |
| `CommandProvider` | `Commands() any` | 提供 Kong 结构体命令声明 |
| `CapabilityProvider` | `Capabilities() []*capabilitytype.Spec`、`OnCapability(context.Context, *capabilitytype.Request) (*capabilitytype.Result, error)` | 声明并处理全局插件能力 |
| `LeaseExpirationHandler` | `OnLeaseExpired(context.Context, *sessiontype.Lease) error` | 接收专属租约到期通知，无需事件订阅 |

两组生命周期分别可选，但每组必须成对实现，不能只写 `OnLoad` 或只写 `OnEnable`。签名不匹配会在启动检查时返回错误。

`OnLoad` 执行前，能力已注入；有配置的插件也已安装正式配置。`OnEnable` 收到的 context 属于启用周期，不因本次 RPC 返回而取消，禁用时会取消。插件应在 `OnDisable` 等待自己启动的后台任务退出，SDK 只排空经自身业务入口登记的调用。

`OnLoad` 失败时应自行清理本次部分创建的资源，`OnEnable` 失败时应自行清理部分启动的任务；不能依赖失败后一定触发对应的卸载或禁用回调。`Unload` 保留连接，允许之后再次 `Load`；`Close` 才结束进程连接。

## 3. 完整插件示例

下面的 `main.go` 同时演示命名配置字段、命名消息能力、事件双模式订阅、普通命令和管理员命令。`/echo 文本` 回复来源会话，`/prefix 新前缀` 提交配置，文本事件 `ping` 由消费者回复，`ping later` 在收到请求时创建临时后台任务。示例的 `token` 只用于演示必填校验。

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/golemwx/sdk/topic"
	"github.com/golemwx/sdk/business/message"
	"github.com/golemwx/sdk/plugin"
	commandtype "github.com/golemwx/sdk/types/command"
	messagetype "github.com/golemwx/sdk/types/message"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// settings 保存可持久化的插件配置
type settings struct {
	Token  string `toml:"token" validate:"required"`  // 正式配置必须填写的值
	Prefix string `toml:"prefix" validate:"required"` // 回复前缀
}

// example 声明唯一配置句柄和需要注入的消息能力
type example struct {
	Settings *plugin.Config[settings] // 命名配置句柄
	Message  message.Ability          // frame 注入的消息能力
	period   context.Context          // SDK 提供的本次启用周期
	tasks    sync.WaitGroup           // 当前周期中临时创建的任务
}

// Metadata 返回固定元数据与消费链提示
func (instance *example) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{
		ID: "prefix-bot", Name: "前缀示例", Priority: 10, Next: false,
	}
}

// Subscriptions 分别声明观察与消费文本事件
func (instance *example) Subscriptions() []*plugintype.Subscription {
	return []*plugintype.Subscription{
		{Topic: topic.MessageText, Mode: plugintype.SubscribeModeObserver},
		{Topic: topic.MessageText, Mode: plugintype.SubscribeModeConsumer},
	}
}

// OnEnable 保存启用周期，收到请求后才创建后台任务
func (instance *example) OnEnable(ctx context.Context) error {
	instance.period = ctx
	return nil
}

// OnDisable 在 SDK 取消启用周期并排空回调后等待临时任务退出
func (instance *example) OnDisable(ctx context.Context) error {
	instance.tasks.Wait()
	return nil
}

// OnObserve 记录投递主题而不参与消费者链决策
func (instance *example) OnObserve(ctx context.Context, event *eventtype.Event) {
	slog.InfoContext(ctx, "观察文本事件", "topic", event.GetTopic())
}

// reply 通过 frame 注入的能力向来源会话回复
func (instance *example) reply(ctx context.Context, source *messagetype.Message, content string) error {
	receiver := source.GetSender()
	if source.GetDirection() == messagetype.DirectionOutbound {
		receiver = source.GetReceiver()
	}
	if receiver.GetUsername() == "" {
		return status.Error(codes.InvalidArgument, "缺少来源会话")
	}

	_, err := instance.Message.Send(ctx, &messagetype.Message{
		Type: &message.TypeText, Receiver: receiver,
		Content: instance.Settings.Snapshot.Prefix + content,
	})
	return err
}

// OnConsume 同步回复 ping，或接受一个属于启用周期的临时任务
func (instance *example) OnConsume(ctx context.Context, event *eventtype.Event) bool {
	if event.GetMessage().GetContent() == "ping later" {
		source := event.GetMessage()
		taskCtx, cancel := context.WithTimeout(instance.period, 30*time.Second)
		instance.tasks.Go(func() {
			defer cancel()
			timer := time.NewTimer(3 * time.Second)
			defer timer.Stop()
			select {
			case <-taskCtx.Done():
				return
			case <-timer.C:
			}

			if err := instance.reply(taskCtx, source, "pong"); err != nil && taskCtx.Err() == nil {
				slog.ErrorContext(taskCtx, "延迟回复失败", "error", err)
			}
		})
		return true
	}

	if event.GetMessage().GetContent() != "ping" {
		return false
	}

	if err := instance.reply(ctx, event.GetMessage(), "pong"); err != nil {
		slog.ErrorContext(ctx, "回复 ping 失败", "error", err)
		return false
	}
	return true
}

// commands 声明管理员命令和普通命令
type commands struct {
	Prefix prefixCommand `cmd:"" name:"prefix" scope:"owner" help:"修改回复前缀"` // 配置命令
	Echo   echoCommand   `cmd:"" name:"echo" aliases:"say" help:"回复文本"`     // 回显命令
}

// prefixCommand 保存本次命令解析的前缀
type prefixCommand struct {
	Value string `arg:"" validate:"required" help:"新的回复前缀"` // 新前缀
}

// Run 提交独立候选配置，由 frame 异步应用
func (command *prefixCommand) Run(ctx context.Context, instance *example) error {
	return instance.Settings.Update(ctx, func(candidate *settings) error {
		candidate.Prefix = command.Value
		return nil
	})
}

// echoCommand 保存本次命令解析的文本
type echoCommand struct {
	Text string `arg:"" help:"回复内容"` // 待回复文本
}

// Run 使用绑定的来源消息和插件实例发送回复
func (command *echoCommand) Run(ctx context.Context, instance *example, invocation *commandtype.Invocation) error {
	return instance.reply(ctx, invocation.GetMessage(), command.Text)
}

// Commands 提供命令结构类型，参数值由每次调用独立解析
func (instance *example) Commands() any {
	return &commands{}
}

// main 检查构造与启动错误，并以非零状态报告失败
func main() {
	config, err := plugin.NewConfig(settings{Prefix: "[机器人] "})
	if err == nil {
		err = plugin.Serve(&example{Settings: config})
	}
	if err != nil {
		slog.Error("插件启动失败", "error", err)
		os.Exit(1)
	}
}
```

frame 提供的消息能力应支持按公共 `Message` 数据发送消息。示例使用入站消息的 `Sender`、出站消息的 `Receiver` 作为会话目标；群会话使用群联系人，发言成员另在 `Member` 中。生产接入方负责构造正确的消息方向和联系人信息。

临时任务只在 `OnConsume` 收到 `ping later` 时创建。它的 context 从 `OnEnable` 保存的启用周期派生，回调返回后仍可运行，禁用时会收到 SDK 的取消信号；不要从本次 `OnConsume` 的 RPC context 派生这类需要继续运行的任务。SDK 先关闭入口并排空回调，再调用 `OnDisable`，示例直接使用 `WaitGroup` 等待这些任务结束，无需额外任务框架。这里返回 true 表示已接受延迟回复，最终发送错误由后台任务记录。

### 引用回复与消息 ID

`Message.Quote` 直接使用 `*messagetype.Message`，与正文的 `Data` oneof 独立存在。文本引用回复需要在 `Quote` 中填写被引用原消息的完整元数据；图片、视频和表情引用回复仍只使用 `Quote.ID` 作为 Core 对应发送接口的 `referID`。不引用时保持 Quote 为 nil。

Core 的文本引用接口为 `SendQuote(ctx, receiver, content, service.QuoteReference)`，SDK 不新增 protobuf 字段、RPC 或 wire 结构，复用 `Message.Quote` 现有字段承载原消息元数据：

| Core `QuoteReference` | SDK `Message.Quote` | 约定 |
| --- | --- | --- |
| `Type` | `Quote.Type.Code` | 原消息类型，取原消息实际类型（如 1、3、34、42、43、47、48、49）；应用消息保留 49，不填写引用回复自身的 57 |
| `NewID` | `Quote.ID` | 原消息服务端 ID，保留完整 uint64 |
| `FromUser`（`fromusr`） | `Quote.Sender.Username` | 原消息来源会话或发送账号：单聊为原发送者，群聊收到时为群 ID，自己发出时为当前账号 |
| `ChatUser`（`chatusr`） | `Quote.Member.Username` | 原消息会话发送者或群成员 ID：单聊与 `fromusr` 相同，群聊收到时为发言成员 |
| `DisplayName`（`displayname`） | `Quote.Sender.Nickname` | 原消息发送者显示名，可选 |
| `Content` | `Quote.Content` | 原消息内容或原始消息 XML |
| `CreateTime` | `Quote.Timestamp` | 原消息创建时间，使用 Unix 秒表示 |
| `Source`（`msgsource`） | 无 | 最小兼容方案不承载，保持空；不得新增字段或用 `Raw`、正文冒充 |

文本引用示例：

```go
reply := &messagetype.Message{
	Receiver: &contacttype.Contact{Username: receiver},
	Type:     &message.TypeQuote,
	Quote: &messagetype.Message{
		ID:        originalID,
		Type:      &message.TypeText,
		Sender:    &contacttype.Contact{Username: originalFromUser, Nickname: "张三"},
		Member:    &chatroomtype.Member{Username: originalChatUser},
		Content:   "原消息内容",
		Timestamp: timestamppb.New(time.Unix(originalCreateTime, 0)),
	},
	Data: &messagetype.Message_Text{
		Text: &messagetype.Text{Content: "收到"},
	},
}
_, err := messages.Send(ctx, reply)
```

示例中的 receiver 是目标会话用户名，originalID 是 uint64 服务端消息 ID，originalFromUser 与 originalChatUser 分别来自原消息的 `fromusr` 与 `chatusr`，originalCreateTime 是原消息 Unix 秒时间，messages 是注入的 message.Ability。`Type` 可省略，由 Frame 根据正文 oneof 推导；显式提供时仍须与正文匹配。SDK 契约允许表情、图片和视频正文同时携带 Quote：文本带 Quote 时由 Frame 调用 SendQuote，需要完整原消息元数据；表情、图片和视频引用回复仍只把 `Quote.ID` 映射为 Core 对应发送接口的 `referID`，不要求完整元数据。其他不支持引用的正文组合必须明确失败，不得丢弃引用后发送普通消息。引用元数据、来源会话匹配、原消息类型限制和零引用 ID 等业务校验由 Core 完成，SDK/RPC 不重复检查，原样透传请求并保留下游错误分类与说明。

接收时，`TypeQuote`（4957）和 `topic.MessageQuote` 专指文本引用消息，其回复正文使用 Text；带引用的表情、图片、视频保持各自类型和主题。订阅所有引用回复时可订阅 MessageAll 并检查 Quote 是否存在。原消息资料复用 Quote 的 Type、Sender、Member、Content、Data、Timestamp、Raw 等字段，只填来源中实际已知的资料，不为了引用去查询或递归展开完整聊天历史。发送文本引用时按上表映射原消息元数据；现有结构不承载 `Source`，不新增或伪造该字段。引用消息的租约与路由依据当前消息的会话，不使用 Quote 中的会话或成员。

服务端消息 ID 全部使用 uint64，包括 Message.ID、Receipt.ID、Revoke.MessageID、撤回能力及 RPC 参数、群事件 SourceMessageID、RecordItem.NewMsgID 和 CDN 上传结果 NewMsgID。本地 ID、UUID、支付消息 ID 和 CDN 文件 ID 按各自语义保留原类型。原 Quote 类型和 Message_Quote oneof 分支已移除，不提供兼容别名；接入代码改为填写 Message.Quote 和对应正文。protojson 将 uint64 输出为十进制字符串，web 适配也应使用整数或十进制字符串处理，避免经过浮点数丢失精度。

### 发送拍一拍

```go
receipt, err := messages.Send(ctx, &messagetype.Message{
	Receiver: &contacttype.Contact{Username: "123456@chatroom"},
	Data: &messagetype.Message_Pat{
		Pat: &messagetype.Pat{To: "wxid_alice"},
	},
})
```

拍一拍作为 Message.data 的 Pat 分支，统一通过 Send 发送。Receiver.Username 是单聊或群会话用户名，Pat.To 是被拍用户的用户名；单聊通常是同一个用户，群聊分别填写群和成员。这些业务参数由下游 Core 校验，SDK/RPC 原样透传，不在本层重复检查。发送时不需要填写 Pat.Conversation 或 Pat.From，发送者由 frame/core 当前登录账号确定。

Send 返回通用 Receipt。frame 根据 Message.Pat 选择 core 的拍一拍发送接口，将 core 确认的消息 ID 和目标会话填入回执，未知时间不伪造，协议中的提示语、后缀和版本不直接作为公共返回字段。接收和发送统一使用 Message.Pat，插件通过 GetPat() 读取载荷。接收时填写已确认的 Conversation、From、To，并按 topic.MessagePat 投递；发送时填写 Receiver 和 Pat.To。发送成功不由 SDK 合成一条接收事件。

### CDN 媒体流式上传

聊天和记录中的文件、图片、视频分别通过 `UploadFile`、`UploadImage`、`UploadVideo` 流式上传，返回的 `message.Media` 可以放入对应消息，也可以复用到笔记或聊天记录条目。朋友圈上传走独立的 `UploadMomentsImage`、`UploadMomentsVideo` RPC，但返回媒体复用同一个 `message.Media`：`file_url` 放在 `FileID`，`file_key` 放在 `AesKey`；缩略图 URL 放在独立 `Thumb.FileID`。朋友圈视频响应额外的 `file_id` 放在 `Media.VideoFileID`。SDK 每次发送 64 KiB 数据块，不传输整个文件的单条 gRPC 消息；frame 和 core 仍可设置总大小上限。

聊天/记录上传使用 `FileUploadMetadata`、`ImageUploadMetadata`、`VideoUploadMetadata`；朋友圈上传使用 `MomentsImageUploadMetadata` 和 `MomentsVideoUploadMetadata`。文件只需提供文件名、MIME 类型和准确大小；聊天图片和视频的 `Purpose` 选择普通聊天资源（`UploadPurposeChat`）或笔记/聊天记录资源（`UploadPurposeRecord`）。上传本身不发送消息。文件接口不区分用途，文件媒体同样可放进笔记或聊天记录。

视频可以不传自定义封面，此时由 core 自动生成。需要指定封面时，设置准确的 `ThumbnailSize` 并传入封面读取器。gRPC 会先发送正文，再发送封面；两条流都必须与声明大小完全一致，frame 的 CDN 实现必须完整消费后才能返回成功。

```go
package mediaexample

import (
	"context"
	"os"

	cdnability "github.com/golemwx/sdk/business/cdn"
	messageability "github.com/golemwx/sdk/business/message"
	cdntype "github.com/golemwx/sdk/types/cdn"
	contacttype "github.com/golemwx/sdk/types/contact"
	messagetype "github.com/golemwx/sdk/types/message"
)

// SendVideo 流式上传视频并发送视频消息
func SendVideo(ctx context.Context, cdn cdnability.Ability, messages messageability.Ability, receiver *contacttype.Contact, path string) error {
	source, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	info, err := source.Stat()
	if err != nil {
		return err
	}
	upload, err := cdn.UploadVideo(ctx, &cdntype.VideoUploadMetadata{
		Purpose:     cdntype.UploadPurposeChat,
		ContentType: "video/mp4",
		Size:        info.Size(),
	}, source, nil)
	if err != nil {
		return err
	}

	_, err = messages.Send(ctx, &messagetype.Message{
		Type:      &messageability.TypeVideo,
		Direction: messagetype.DirectionOutbound,
		Receiver:  receiver,
		Data: &messagetype.Message_Video{
			Video: &messagetype.Video{
				Media:    upload.GetMedia(),
				Thumb:    upload.GetThumb(),
				Duration: upload.GetDuration(),
			},
		},
	})
	return err
}
```

发送普通文件时，将 `UploadFile` 返回的 `Media` 放入 `messagetype.File.Media`；图片将 `UploadImage` 返回的正文和缩略图分别放入 `messagetype.Image.Media` 与 `Image.Thumb`；视频用 `UploadVideo` 返回的 `Media`、`Thumb` 和 `Duration` 构造 `Video`。

`UploadImage` 和 `UploadVideo` 的结果也能用于笔记和聊天记录。将返回媒体构造成已有的 `Message.Image` 或 `Message.Video`，再放入 `RecordItem.Message`，最后把条目加入 `Note.Items` 或 `Record.Items`：

```go
image, err := cdn.UploadImage(ctx, &cdntype.ImageUploadMetadata{
	Purpose: cdntype.UploadPurposeRecord,
	Size:    imageSize,
}, imageReader)
if err != nil {
	return err
}

item := &messagetype.RecordItem{Message: &messagetype.Message{
	Data: &messagetype.Message_Image{Image: &messagetype.Image{
		Media: image.GetMedia(),
		Thumb: image.GetThumb(),
	}},
}}
note := &messagetype.Note{Items: []*messagetype.RecordItem{item}}
record := &messagetype.Record{Items: []*messagetype.RecordItem{item}}
```

### CDN 媒体流式下载

聊天图片、视频、视频封面和文件分别通过 `DownloadImage`、`DownloadVideo`、`DownloadVideoCover`、`DownloadFile` 获取 `io.ReadCloser`。这些方法对应 core Swagger 中的 `/api/cdn/download/image`、`video`、`video_cover`、`file` 路由。读取完成或提前退出时都应关闭读取器；下载内容通过 gRPC 服务端流逐块传输。

下载参数使用 `DownloadMetadata{Media: ...}`，聊天媒体 ID、AES key、原始大小等字段取自已有 `message.Media`。core Swagger 没有朋友圈专属 CDN 下载路由；朋友圈媒体的 `FileID` 实际存放 URL，不能当作聊天 CDN 文件 ID 传给这些下载方法。

```go
package mediaexample

import (
	"context"
	"io"

	cdnability "github.com/golemwx/sdk/business/cdn"
	cdntype "github.com/golemwx/sdk/types/cdn"
	messagetype "github.com/golemwx/sdk/types/message"
)

// SaveImage 流式下载图片正文到目标
func SaveImage(ctx context.Context, cdn cdnability.Ability, destination io.Writer, image *messagetype.Image) error {
	reader, err := cdn.DownloadImage(ctx, &cdntype.DownloadMetadata{Media: image.GetMedia()})
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()

	_, err = io.Copy(destination, reader)
	return err
}
```

### 其余业务能力

新增业务能力沿用各域的 Core 操作名，并在插件结构体中声明对应导出字段：

- `miniapp.Ability`：小程序登录、运行时、数据操作、手机号、头像、使用记录和授权
- `moments.Ability`：时间线、用户页、详情、发布、评论、操作、同步、删除和隐私
- `official.Ability`：公众号关注、取消关注、A8Key、JSAPI、OAuth 和文章阅读点赞
- `payment.Ability`：银行卡列表、收款二维码、收款和红包
- `user.Ability`：当前账号资料、头像、二维码、隐私、微信号、安全设备和运动上报

朋友圈发布使用 `cdn.Ability.UploadMomentsImage` 或 `UploadMomentsVideo` 取得的媒体 URL，再填写 `moments.PostParams.ImagesURL`、`VideoURL` 和 `CoverURL`，不在发布 RPC 内嵌大媒体。`user.Ability.UploadAvatar` 与 `miniapp.Ability.UploadAvatarImg` 接收图片字节；Core 对头像有大小和格式限制，调用方应避免传入超大图片。其他参数的普通业务校验仍由 frame 和 Core 执行，SDK 只检查空参数、空列表元素和缺失结果等 RPC 契约。

朋友圈评论入参 `CommentParams.object_create_time` 与结果字段 `CommentInfo.create_time`、`Object.create_time` 均为 Unix 秒的 `int64`，可表达完整 Unix 时间范围；`object_create_time` 可省略，填写时取对应朋友圈的 `Object.create_time`。

登录、同步和上报服务不通过业务能力调用。账号状态由 `types/system` 事件和生命周期提供，消息及其他资料变化由事件订阅提供；插件不应自行启动这些服务。

## 4. 配置发现与纯数据限制

### 命名字段与匿名嵌入

示例使用 `Settings *plugin.Config[settings]`，访问方式是 `instance.Settings.Snapshot`、`instance.Settings.Update(...)`。也可以改成匿名嵌入，下面的类型片段复用上一节的 `settings` 和导入：

```go
// embeddedExample 通过匿名配置与消息能力声明依赖
type embeddedExample struct {
	*plugin.Config[settings] // 匿名配置句柄
	message.Ability          // 匿名消息能力
}
```

匿名配置通过 `&embeddedExample{Config: config}` 传入，可直接访问 `instance.Snapshot` 和 `instance.Update(...)`。无论使用哪种形式，句柄都必须由 `NewConfig` 成功构造，不能使用 nil 或 `&plugin.Config[settings]{}`。每个插件最多一个句柄；导出的命名字段和匿名嵌入可以二选一，不能同时放两个。

发现和注入只扫描插件结构体的直接字段，不递归扫描嵌套业务对象。能力字段也可命名或匿名，但必须是可设置的导出字段，且类型精确对应 `cdn.Ability`、`message.Ability`、`contact.Ability`、`chatroom.Ability`、`favorite.Ability`、`label.Ability`、`miniapp.Ability`、`moments.Ability`、`official.Ability`、`payment.Ability`、`user.Ability`、`session.Ability`、`capability.Ability`；自行扩展的接口不会按其方法集合自动注入。多个 `Ability` 匿名嵌入会发生字段名冲突，应改用不同命名字段。

### NewConfig 的返回值

签名为 `NewConfig[T any](defaults T) (*Config[T], error)`。必须处理错误：类型不受支持、默认值不能编码为 TOML，或编码后不能解码为独立副本，都会构造失败。

构造只检查类型和默认模板的往返编码，不执行 `validate` 标签或业务 `Validate()`。因此示例故意没有默认 `Token`，仍可启动并通过 `Descriptor.DefaultConfig` 上报模板，但模板不能直接作为有效正式配置使用。frame 必须让用户补齐必填值后再检查、安装，不能以构造成功替代正式校验。

`T` 顶层必须是结构体，不能是结构体指针。字段递归限定为可独立复制的 TOML 纯数据：

- 布尔、字符串、整数和浮点数，以及这些底层种类的命名类型
- 导出字段组成的非递归结构体，另支持 `time.Time`
- 上述类型的指针、切片、数组，以及字符串键的 map

接口、函数、channel、复数、`uintptr`、不安全指针、非字符串键 map、递归类型和一般结构体中的未导出字段均不支持。类型检查也会检查标为 `toml:"-"` 的字段，不能利用该标签在配置里存放客户端、锁或其他运行资源；这些资源应放在插件实例的独立字段中。底层种类通过检查仍不保证具体默认值能通过 TOML 编码，构造错误依然需要处理。

### 解码与校验

配置输入是本插件的完整 TOML 配置段，不包含 frame 总配置的外层表。每次解码都先恢复固定默认模板，再覆盖输入，不会把输入当成对上一份正式配置的增量补丁。缺失普通字段继承默认值，显式提供的 map 和切片整体替换默认集合，显式空集合可以清空默认项。

SDK 拒绝未知字段、类型错误和非法 TOML，之后检查 `validate` 标签，并在 `*T` 实现 `Validate() error` 时调用自定义业务校验。校验应保持无副作用，避免依赖正在运行的客户端或资源；预检和正式应用可能分别执行校验。

`CheckConfig(ctx, data) (changed bool, err error)` 不修改正式配置或 `Snapshot`，不写文件，不执行生命周期。比较使用补齐默认值后的规范 TOML，所以只修改注释或字段顺序通常不会触发变化。尚无正式配置时，即使内容等于默认模板，也需要校验和首次安装。始终先检查 `err`，不能在校验失败时根据 `changed` 决定应用。

正式配置与候选内容一致时，`CheckConfig` 可以直接返回 `false, nil` 而跳过业务校验；`ApplyConfig` 自身仍保留解码和校验边界。

## 5. Snapshot 与 Update

`Snapshot T` 是当前加载周期的独立工作副本，构造与发布时通过 TOML 创建，不与默认参数或私有正式配置共享 map、切片、指针。读取它不会每次复制整个配置。

直接修改 `Snapshot` 只改变本周期的公开副本，不持久化，也不改变私有正式配置。并发回调修改该副本时，插件自行同步；后台任务应在周期切换前结束，不能保留旧副本引用并在重载后继续写。发布新周期配置后，旧的临时修改会被丢弃；相同配置且健康加载的应用通常直接跳过，不应把它当作强制重建副本的方法。

`Update(ctx context.Context, mutate func(*T) error) error` 从私有正式配置创建独立候选，再运行修改回调、标签校验、业务校验和编码，随后请求 frame 保存。它不从 `Snapshot` 构造候选，因此临时改过 `Snapshot.Token` 不会夹带到下一次持久化更新。

使用约束如下：

- 需要已经初始化、安装正式配置并启用业务，frame 还要提供 `SaveConfig`
- 生命周期控制回调内不能提交更新；修改回调不得递归 `Update`，也不得保留候选指针或内部集合供之后修改
- 从开始构造候选起至本次应用收尾，仅允许一个更新；在途第二次更新直接失败，不排队合并
- 候选与正式配置相同则直接返回 nil，不保存、不排队应用
- 有变化时，成功仅表示保存完成且应用已受理；当前业务回调仍读旧 `Snapshot`，应用要等待旧调用退出

修改回调、校验或保存失败会释放占位，且不会发布新副本。使用 `omitempty`、nil 指针等省略值时，如果编码后重新补默认值会改变候选含义，`Update` 会在保存前拒绝；清空配置应显式设置可往返编码的值或空集合，不能假定省略等于删除。

## 6. Kong 命令与 owner

`Commands() any` 应返回结构体或非空结构体指针，至少包含一个主命令。SDK 从结构类型建立描述，每次执行都会创建全新的零值参数对象，因此不要依赖 `Commands()` 返回对象中预先填入的字段值；默认值应通过 Kong 的 `default` 等标签声明。

示例中的 `cmd:""`、`name`、`aliases`、`arg`、`help` 是命令声明；`scope:"owner"` 是 SDK 使用的执行范围。普通命令默认 `user`，管理员范围沿父命令继承，子命令写 `scope:"user"` 也不会放宽父级要求。

执行 `Run` 前会校验实际选中路径上的根、父和叶子命令普通参数的 `validate` 标签，不递归校验未选中的兄弟命令，并按下面的实际类型绑定参数：

| Run 参数 | SDK 提供的值 |
| --- | --- |
| `context.Context` | 本次命令调用 context |
| 插件具体指针类型，例如 `*example` | 传入 `Serve` 的插件实例 |
| `*commandtype.Invocation` | 本次调用输入，包括 `Raw`、`Owner`、来源 `Message` |

`Run` 返回 `error`，业务回复通过注入能力发送；`frame.Client.Command` 的字符串返回值承载帮助和命令参数提示，并不收集日志或业务回复。SDK 解析阶段发现缺参、多参、未知命令或参数时，会返回包含具体原因及统一模板帮助的字符串和 nil error；只有参数解析成功后进入命令节点 `Run`，其业务错误才作为 error 返回。`--help`、`-h` 由 SDK 保留，不能再声明同名长选项或短选项。

输入一个仍有子命令的命令节点但没有选择子命令时，例如 `/example`，SDK 会返回该节点的帮助文本，与显式输入 `/example --help` 相同。叶子命令缺少必填参数时，例如 `/example call`，SDK 返回 `缺少参数 <text>` 和 `用法: /example call <text>` 帮助文本；Frame 可将这个成功文本作为命令提示渲染并回复。Frame 进程内构造的命令也可通过 `frame.NewCommandSet` 获取相同的描述、解析、校验和帮助入口，并在 `Run` 中附加绑定本地命令所需的依赖。

命令解析由插件进程内的 SDK 执行。SDK 更新不会改变已经构建的插件二进制；部署使用新版参数提示时，需要用包含该命令解析行为的 SDK 重新构建对应插件。

```go
commands, err := frame.NewCommandSet(provider.Commands())
if err != nil {
	return err
}
descriptor := commands.Schema()
notice, err := commands.Run(ctx, invocation, instance, hostDependency)
```

内部命令执行的词法规则是：按空白分词，支持单双引号、空参数和反斜杠转义，只移除第一个 token 的一个前导 `/`。例如 `/echo "带空格的文本"` 会保留一个完整文本参数；引号或转义未闭合会报错。分词实现放在 `internal/command`，插件不直接调用它。

frame 必须根据可信来源确定管理员，再设置 `Invocation.Owner`；不能直接相信消息中自报的身份。SDK 根据命令路径再次检查 owner 范围，管理员命令的帮助也受此范围约束。SDK 不会自行查询管理员或识别消息发送者身份。

主命令和别名索引、跨插件冲突处理、最终选择唯一插件，以及把返回的帮助发给用户，均由 frame 路由层实现。

## 7. Observe 与 Consume

`Subscriptions` 使用 `topic` 常量。`topic.Match(subscription, actual)` 按主题相等或订阅加 `::` 前缀匹配：`MessageAll` 覆盖所有聊天消息，`MessageSystem` 覆盖撤回和拍一拍，`ChatroomMemberAll` 覆盖成员入群、退群和资料变更。具体子主题不反向匹配父主题，`contact` 不匹配 `contact_extra::updated`，不支持通配符表达式。

相同主题和模式的重复声明会去重。多个重叠订阅命中同一事件时，每种模式只调用一次；同一插件同时声明 Observer 和 Consumer 时仍分别调用一次。所有主题常量均带模块前缀，载荷类型在各自业务包中声明。

事件使用 `eventtype.Event`，共同字段为 `ID`、`Topic`、`Timestamp`，业务载荷放在 `Data` oneof 中。`Timestamp` 是 frame 确认并形成该事件的时间，消息自身的时间仍在 `Message.Timestamp`；均使用 `google.protobuf.Timestamp`。SDK 不新增主题与载荷的运行时校验，也不保留旧的 `plugintype.Event` 别名。

下面由 frame 构造一个已确认的成员入群事件；资料变化则使用对应载荷的 Before、After 和 ChangedFields，复用已有 Contact、Member 与标准 FieldMask：

```go
import (
	"github.com/golemwx/sdk/topic"
	chatroomtype "github.com/golemwx/sdk/types/chatroom"
	eventtype "github.com/golemwx/sdk/types/event"
	"google.golang.org/protobuf/types/known/timestamppb"
)

event := &eventtype.Event{
	ID: "frame-assigned-id", Topic: topic.ChatroomMemberJoined,
	Timestamp: timestamppb.Now(),
	Data: &eventtype.Event_ChatroomMemberJoined{
		ChatroomMemberJoined: &chatroomtype.MemberJoined{
			Chatroom: "room@chatroom",
			Member: &chatroomtype.Member{Chatroom: "room@chatroom", Username: "alice"},
		},
	},
}
```

插件通过 `event.GetMessage()`、`event.GetContactUpdated()`、`event.GetChatroomMemberJoined()` 等 getter 读取载荷，也可对 `event.GetData()` 做类型 switch。聊天系统提示继续使用 Message：撤回提示使用 Message.System.Revoke，携带被撤回消息的服务端 MessageID 和 Conversation；拍一拍直接使用 Message.Pat，携带参与者和 Conversation，收发共用一个入口。未解析提示使用空 System，原文和显示文字仍在 Message.Raw、Content 中。拍一拍来自系统消息的协议分类保留在 Type.Code，主题仍为 message::system::pat，无需把载荷再包进 System。

消息、机器人系统、联系人、群和聊天系统提示均可观察或消费。Observer 和 Consumer 都可以调用发送消息等能力；Consumer 用于参与按优先级协调的响应链，不按“是否通知事件”限制订阅。命令识别仍由 frame 仅对入站文本消息执行。

frame 分别调用 `client.Observe(ctx, event) error` 和 `client.Consume(ctx, event) (bool, error)`。正常调用时，`Client` 已在 RPC 前按主题和模式过滤，不匹配时分别返回 nil、`false, nil`；插件端仍保留订阅检查，用于拒绝错误投递。声明观察必须实现无返回值的 `OnObserve`，声明消费必须实现只返回处理结果的 `OnConsume`。插件应自行处理或记录回调中的业务错误；`OnConsume` 返回 `false` 表示本次未成功处理并允许链继续。客户端方法的 `error` 仅表示 RPC、运行时或进程调用错误。

观察者独立接收，不报告消费者链结果；观察回调中的业务错误由插件自行处理或记录，不应因此终止消费者链。同一事件的观察与消费可能并发，插件自行保护两类回调共享的可变资源。

`frame.Client` 只返回单个插件的消费结果，不调度整个链。frame 路由层应按 `Metadata.Priority` 数值从小到大排序，并按 `Metadata.Next` 实现以下消费规则：

| 本次结果 | frame 的链行为 |
| --- | --- |
| `client.Consume` 返回错误 | RPC、运行时或进程调用失败；记录错误并继续 |
| `handled == false` | 插件未成功处理，继续下一个消费者 |
| `handled == true` 且 `Next == true` | 已处理，继续下一个消费者 |
| `handled == true` 且 `Next == false` | 结束消费者链 |

停止消费者链不取消独立观察投递，也不撤销资料变化或否决启动、登出、停止。`Client.Consume` 从载荷提取会话，有其他插件持有该会话的有效租约时在 RPC 前返回 `false, nil`；持有插件仍须匹配订阅。租约不会增加订阅、强制消费成功或改变命令路由。

| 载荷 | 会话租约目标 |
| --- | --- |
| 普通 Message、未解析聊天系统提示 | 入站 Sender.Username，出站 Receiver.Username；群会话使用群联系人，发言成员在 Message.Member |
| 已解析撤回、拍一拍 | 优先 Revoke.Conversation 或 Pat.Conversation，缺省时使用 Message 的会话 |
| 群 Joined、Left | Chatroom.Username |
| 群 Updated | After.Username，缺省时使用 Before.Username |
| 群成员与公告事件 | Chatroom |
| 机器人系统、联系人事件 | 无聊天会话，正常进入消费链 |

事件生产、缓存差异确认、队列、插件管理器、目录扫描与全局消费者调度由 frame 仓库负责，当前实现以该仓库为准。SDK 已提供上述契约与投递入口，不提供历史重放、自动重试或可靠投递。Start 在事件入口启用后投递，LoggedIn 与基础缓存就绪的 Ready 分开，Stop 在 Disable/Unload 前按有界预算投递给观察者和消费链。专属租约到期通知的行为见第 13 节，完整业务语义见 [事件主题与载荷设计方案](../topic/事件主题与载荷设计方案.md)。

## 8. frame 初始化与单连接管理

`frame.NewServices(implementations ...any) (*Services, error)` 在 frame 启动时调用一次，所有插件共用同一个 `*Services`。它识别 CDN、消息、联系人、群、收藏、标签、小程序、朋友圈、公众号、支付和当前账号十一类 `business/*` 接口；方法名与签名互不冲突的接口可以由同一个对象实现，但 `moments.Ability` 与 `user.Ability` 都声明了 `SetPrivacy`，签名分别为 `(ctx, id uint64, public bool)` 和 `(ctx, function, value int32)`，必须拆分为不同对象。重复注册同一接口返回 `codes.AlreadyExists`，nil 或没有实现任何支持接口的对象返回 `codes.InvalidArgument`。业务实现可能被多个插件同时调用，存在共享可变状态时由实现按实际需要保护。

`frame.Open(ctx context.Context, path string, services *Services, callbacks Callbacks) (*Client, error)` 启动进程、读取描述并注册到共享服务集，不隐式加载或启用业务。服务集自动维护全局能力索引和租约，不能为每个插件重新构造。典型顺序如下：

```text
Open：启动连接，内部 Describe 读取固定声明并登记共享服务
  → Describe（按需）：取得缓存声明的独立副本，不再发起 RPC
  → Initialize：注册反向服务并注入能力
  → 有配置时 CheckConfig → ApplyConfig：检查并首次安装正式配置
  → Load：创建加载期资源
  → Enable：开放业务入口
```

`Descriptor.HasConfig == false` 时必须跳过 `CheckConfig` 和 `ApplyConfig`，直接在初始化后加载。空结构体 `Config[struct{}]` 仍然是已声明配置，不能依据模板字节是否为空来判断。

下面是 frame 接入代码，可放在接入方的独立 Go 文件中。`implementations` 是实际业务实现；每个 `Launch` 的 `Data` 是抽取出的本插件完整配置段，`Callbacks` 绑定本插件的保存和应用通知。调用方启动时使用 `StartPlugins`，退出时关闭返回的全部客户端；返回的共享服务集也用于路由查询：

```go
package integration

import (
	"context"

	"github.com/golemwx/sdk/frame"
)

// Launch 收集单个插件的启动路径、配置与回调
type Launch struct {
	Path      string          // 插件可执行文件路径
	Data      []byte          // 本插件完整 TOML 配置段
	Callbacks frame.Callbacks // 本插件的保存与应用通知
}

// StartPlugins 构造一次共享服务，连接失败时关闭本次已启动的全部插件
func StartPlugins(ctx context.Context, implementations []any, launches []Launch) (*frame.Services, []*frame.Client, error) {
	services, err := frame.NewServices(implementations...)
	if err != nil {
		return nil, nil, err
	}

	var clients []*frame.Client
	started := false
	defer func() {
		if !started {
			for _, client := range clients {
				_ = client.Close()
			}
		}
	}()

	for _, launch := range launches {
		client, err := StartPlugin(ctx, launch.Path, services, launch.Callbacks, launch.Data)
		if err != nil {
			return nil, nil, err
		}
		clients = append(clients, client)
	}

	started = true
	return services, clients, nil
}

// StartPlugin 按公开控制顺序启动，失败时关闭已创建的连接
func StartPlugin(ctx context.Context, path string, services *frame.Services, callbacks frame.Callbacks, data []byte) (*frame.Client, error) {
	client, err := frame.Open(ctx, path, services, callbacks)
	if err != nil {
		return nil, err
	}

	started := false
	defer func() {
		if !started {
			_ = client.Close()
		}
	}()

	descriptor, err := client.Describe(ctx)
	if err != nil {
		return nil, err
	}
	if err := client.Initialize(ctx); err != nil {
		return nil, err
	}
	if descriptor.GetHasConfig() {
		if _, err := client.CheckConfig(ctx, data); err != nil {
			return nil, err
		}
		if err := client.ApplyConfig(ctx, data); err != nil {
			return nil, err
		}
	}
	if err := client.Load(ctx); err != nil {
		return nil, err
	}
	if err := client.Enable(ctx); err != nil {
		return nil, err
	}

	started = true
	return client, nil
}
```

各业务域可以由不同对象实现，再以 `[]any` 传入；方法名与签名互不冲突的接口（如 `cdn.Ability` 与 `message.Ability`）也可以由同一个对象实现后只传一次。存在同名方法的接口必须按实际签名判断：`moments.Ability.SetPrivacy(ctx, id uint64, public bool)` 与 `user.Ability.SetPrivacy(ctx, function, value int32)` 签名不同，Go 无法由同一类型同时实现，必须拆分给两个对象并分别传入；即使同名方法签名相同，只要业务语义不同也应按接口拆开实现。没有平台业务依赖时可不传业务实现，`NewServices()` 仍提供内置租约和插件能力路由。不要传未实现的 nil 占位。

调用方通过 `client.Describe(ctx)` 取得启动时缓存声明的独立 clone，用于读取订阅、命令、配置模板或建立路由，不重复 RPC。示例在初始化前读取它以判断 `HasConfig`。使用完成后用 `defer func() { _ = client.Close() }()` 释放连接。

`Open` 使用的 context 控制启动过程，启动成功后客户端有独立连接生命周期，不能依靠取消启动 context 来替代 `Close`。SDK 使用 `Endpoint.Context` 接收 go-plugin 在 `GRPCClient` 中传入的真实进程退出 context；退出信号立即取消连接生命周期并清理租约，不轮询 gRPC 连接状态。`Close` 则负责移除连接的能力声明、停止后台应用任务、尝试卸载并结束子进程，重复调用返回第一次关闭的结果。

`Describe` 和 `CheckConfig` 不要求先执行资源生命周期，但实际加载前必须完成初始化和配置安装。`Initialize` 不调用 `OnLoad`，也不验证平台业务是否全部可用：反向客户端会被注入，未向 `NewServices` 注册的业务在实际调用时返回 `codes.Unimplemented`。frame 应按插件实际使用的能力提供实现。

### 启动参数与回调

| Open 参数 | 作用 |
| --- | --- |
| `ctx context.Context` | 控制本次启动，SDK 握手还有固定 15 秒超时 |
| `path string` | 必填可执行文件路径，相对路径基于 frame 当前工作目录 |
| `services *frame.Services` | 必填，同一 frame 全部插件共享的服务集 |
| `callbacks frame.Callbacks` | 当前连接的三个可选回调，可使用零值 |

`Callbacks` 仅有以下字段，不再逐个携带业务服务：

| 字段 | 作用 |
| --- | --- |
| `SaveConfig func(context.Context, []byte) error` | 持久化本连接所属插件的完整配置段 |
| `BeforeApply func(context.Context) error` | 自动应用前暂停本插件路由 |
| `AfterApply func(error)` | 自动应用后更新状态与路由 |

单次控制和业务调用的预算由调用方 context 决定，应在调用前设置所需 deadline。跨插件能力转发内部还设置 30 秒兜底，租约到期通知设置 10 秒兜底，调用方更短的 deadline 优先。保存后的自动配置应用使用连接生命周期下的 30 秒预算，失败候选清理与关闭卸载另有 10 秒清理预算；这些都不是公开可配置字段。

控制调用由 SDK 串行保护，重叠的控制操作可能直接失败，不会形成通用管理队列。frame 应协调文件变更、启停、关闭与自动配置应用，不能并发发起相互冲突的控制流程。

## 9. 配置保存与异步应用

### 插件发起 Update

frame 的 `SaveConfig` 接收的是单个插件完整 TOML 段，插件身份已经由连接确定，不通过输入中的 ID 选择其他插件。接入方应在自己的总配置中只替换这一段并保留其他插件内容，或写入该插件专属文件；不能把这段数据直接覆盖成所有插件共用的配置文件。

以完整示例为例，首次正式配置可以是：

```toml
token = 'local-demo-token'
prefix = '[机器人] '
```

`SaveConfig` 应在持久化完成后返回，失败则返回错误。它不能同步调用或等待本连接的 `ApplyConfig`、重载或命令排空。否则会形成“命令等待保存、保存等待重载、重载等待命令退出”的相互等待。

现有 `frame.Client` 在保存成功后自行排队，后台执行以下流程，无需保存回调再次启动应用：

```text
插件命令 Update
  → frame SaveConfig 持久化
  → SDK 排队并返回保存响应
  → 插件当前命令可以退出

frame 后台任务
  → BeforeApply(ctx)
  → ApplyConfig(ctx, 已保存内容)
  → 失败时尝试释放候选占位
  → AfterApply(err)
```

`BeforeApply` 返回错误时不进入应用；文件已经保存，不能因此向用户报告“保存失败”。`AfterApply` 的 nil 表示本次应用完成，非 nil 表示应用失败，frame 应据此刷新可用状态和路由。`AfterApply` 在应用任务本身执行，禁止在该回调内调用或同步等待本连接的 `Close`，因为关闭要等待应用任务退出。

两个钩子均可留空，但 SDK 不会代替接入方暂停或恢复全局路由；没有 `AfterApply` 时，后台应用错误只会记录日志。回调必须及时返回，SDK 不能强制结束一个忽略取消信号的接入方函数。

### 文件监听与手动 ApplyConfig

SDK 不扫描插件目录，不定义总 TOML 的外层表结构，也不监听文件。frame 自行完成以下流程：

1. 监听并解析自己的配置文件，为受影响插件提取完整配置段
2. 用 `CheckConfig` 预检，先处理错误，再判断是否变化
3. 保留刚才通过检查的同一份字节，暂停本插件路由
4. 调用 `ApplyConfig` 并等待返回，根据结果刷新状态和路由

直接调用 `Client.ApplyConfig` 不执行 `SaveConfig`，也不自动执行 `BeforeApply`、`AfterApply`；这两个钩子只用于保存后的后台应用路径。手动调用方必须自己完成持久化和路由协调。

保存会触发文件监听通知，frame 需要记录已保存或待应用内容，过滤自身写入导致的重复通知，避免和后台任务重复控制同一连接。SDK 对内容的规范化比较可过滤注释等无效变化，但不代替文件监听调度。配置段删除、命令名冲突、队列与重试策略也由 frame 明确规定。

`CheckConfig` 返回未变化不等于故障实例已恢复；如要重试先前失败的加载，应在管理流程中明确调用 `ApplyConfig`，而不是只刷新为正常状态。

## 10. 配置重载与失败状态

第一次 `ApplyConfig` 只安装正式配置和 `Snapshot`，不执行加载或启用回调，之后仍需显式 `Load`、`Enable`。已尝试加载的实例再次应用时执行资源重载：

```text
关闭业务入口，取消启用周期并等待在途调用退出
  → OnDisable（需要停止启用期时）
  → OnUnload（存在已加载资源时，仍读旧 Snapshot）
  → 发布新正式配置与独立 Snapshot
  → OnLoad（读取新 Snapshot）
  → 原先需要恢复启用时 OnEnable
```

健康且配置未变化的已加载实例通常跳过重载。已加载但禁用的实例重载后保持禁用。失败实例可以重试应用，但 frame 必须跟踪期望启用状态；例如新配置加载失败后再修复，可能还需要显式 `Enable`，不能只依据文件值推断插件已经运行。

| 失败阶段 | 当前行为 |
| --- | --- |
| 解码或校验 | 不发布新配置，不执行资源重载 |
| `Update` 修改或保存 | 返回错误，不发布新配置 |
| 排空或 `OnDisable` | 保持入口关闭，不继续卸载与发布 |
| `OnUnload` | 不发布新配置，不继续加载新资源 |
| 新配置 `OnLoad` | 新配置已经发布，入口保持关闭 |
| `OnEnable` | 入口保持关闭，按实际状态保留加载资源 |

SDK 不自动回滚文件、正式配置或已经释放的旧资源，也不自动反复重试。释放候选占位只是允许后续管理操作，不是回滚。frame 应区分“已保存、待应用”“已保存、应用失败”和“已应用”，并由管理员修复或明确重试。

## 11. 单实例锁与日志

`plugin.Serve` 在声明检查后按 `Metadata.ID` 获取非等待的操作系统文件锁。同一锁目录下，同 ID 的第二个进程会启动失败；插件 main 必须记录错误并以非零状态退出。

插件子进程工作目录固定为 frame 启动时的工作目录，锁路径为该目录下的 `.run/plugin-<ID>.lock`。因此，frame 的资源路径和插件锁都随启动工作目录变化，而不随可执行文件位置变化。Windows 同时为 `.run` 设置隐藏属性；Unix 使用点号目录的隐藏约定。不再提供自定义工作目录、锁目录、业务启动参数或附加环境变量选项。

frame 主进程通过公开的 `frame.AcquireInstanceLock() (io.Closer, error)` 获取同一工作目录下的 `.run/frame.lock`，启动时只调用一次并持有到退出，不能由每个 `frame.Open` 重复获取。以下封装应由 frame 主进程入口调用一次，`run` 负责构造共享服务、启动插件和运行主循环：

```go
package integration

import "github.com/golemwx/sdk/frame"

// RunFrame 在整个主循环期间持有部署实例锁
func RunFrame(run func() error) error {
	lock, err := frame.AcquireInstanceLock()
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()

	return run()
}
```

锁文件保留不代表进程仍在运行，互斥依据是操作系统文件锁，关闭句柄或进程退出后释放。同一部署目录构成一个锁范围；SDK 不增加全机器或跨部署的分布式锁。

上述环境变量约束指不增加用户自定义业务变量。go-plugin 自身使用的握手和自动 TLS 环境变量仍由依赖内部管理，SDK 不把它们暴露为插件启动选项。

插件可以使用标准库 `slog`。进入 `Serve` 后 SDK 建立日志桥接并附加插件身份；`Open` 将 go-plugin 进程日志和插件日志统一交给 frame 的 `slog`。frame 应在启动插件前配置好默认 logger，日志接收不通过单插件回调或输出字段配置。业务输出应通过能力调用完成；日志或命令 `Run` 返回 nil 不会自动变成消息回复。

## 12. gRPC 错误与调用预算

业务回调可以直接返回 `status.Error(codes.InvalidArgument, "原因")` 或 `status.Errorf(...)`。跨进程边界保留标准 gRPC 状态；未分类的普通错误会记录内部日志并转换为 `codes.Internal`，当前回调中的 panic 也会转换为 `codes.Internal`。SDK 没有额外的公共错误类型、分类协议或转换 API。

调用方使用 `status.Code(err)` 分支处理，取消和超时分别是 `codes.Canceled`、`codes.DeadlineExceeded`。不要依赖跨进程错误与本地 `context.Canceled`、`context.DeadlineExceeded` 的 `errors.Is` 匹配。下面的代码可独立编译：

```go
package diagnostics

import (
	"context"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// LogCallFailure 按标准状态记录跨进程调用失败
func LogCallFailure(ctx context.Context, err error) {
	if err == nil {
		return
	}

	switch status.Code(err) {
	case codes.Canceled:
		slog.InfoContext(ctx, "调用已取消")
	case codes.DeadlineExceeded:
		slog.WarnContext(ctx, "调用已超时")
	default:
		slog.ErrorContext(ctx, "调用失败", "code", status.Code(err), "error", err)
	}
}
```

| 情况 | 标准状态 |
| --- | --- |
| 非法输入、非正数租约时长、经全局路由调用自身能力 | `codes.InvalidArgument` |
| 目标已有有效租约、重复注册业务或插件连接 | `codes.AlreadyExists` |
| 续期或释放其他插件的租约、越权执行管理员命令 | `codes.PermissionDenied` |
| 租约不存在或已到期、没有提供者声明目标全局能力 | `codes.NotFound` |
| 调用插件或胜出提供者未启用、正在停止或重载 | `codes.FailedPrecondition` |
| frame 没有注册所需平台业务服务 | `codes.Unimplemented` |
| 能力请求或结果载荷超过 4 MiB | `codes.ResourceExhausted` |

消息撤回的内部 `Revoke.Response` 仍保留 `code`、`message` 业务字段，`code == 0` 表示成功。这不是已删除的通用错误分类协议。公开 `message.Ability.Revoke` 仍只返回 `error`，SDK 客户端会检查该响应，非零业务码转换为 `status.Error(codes.Internal, message)`；插件不需要也不能直接导入内部 RPC 类型。

控制调用、事件、命令和反向业务调用应传入调用方已有的 context，或用 `context.WithTimeout` 缩小预算。内部能力转发的 30 秒、到期通知的 10 秒兜底不替代调用方 deadline，也不会自动重试失败的业务调用。

## 13. 联系人与整群会话租约

插件在导出直接字段中声明 `session.Ability`，初始化后即可使用：

| 方法 | 语义 |
| --- | --- |
| `Acquire(ctx, target string, ttl time.Duration) (*sessiontype.Lease, error)` | 对联系人 username 申请独占租约，ttl 必须为正数 |
| `Renew(ctx, id string, ttl time.Duration) (*sessiontype.Lease, error)` | 只续期自己持有的有效租约，从当前时间重新计算到期时间 |
| `Release(ctx, id string) error` | 只释放自己持有的有效租约，不发送到期通知 |

`target` 使用联系人 username，群也作为一个联系人；群租约覆盖整个群，不按 `Message.Member` 划分。入站消息取 `Message.Sender.Username`，出站消息取 `Message.Receiver.Username`，与 `Client.Consume` 的过滤目标一致。租约的公共字段是 `ID string`、`Target string`、`ExpiresAt *timestamppb.Timestamp`，可用 `lease.GetExpiresAt().AsTime()` 读取到期时间；修改返回的副本不会改变 frame 中的租约事实。

同一目标已有有效租约时，其他插件申请返回 `codes.AlreadyExists`；持有者重复申请也不会隐式续期，应使用 `Renew`。每次消费消息都不会自动续期。插件身份由实际连接绑定，请求不接受自报的持有者 ID；对其他插件租约的续期和释放返回 `codes.PermissionDenied`。旧租约到期后不能用原 ID 恢复，需要重新 `Acquire`。

以下插件类型可放入独立文件，并交给 `plugin.Serve(&conversation.Handler{})` 启动。业务回调可调用 `Start`、`Renew`、`Finish`；示例不保存共享的可变租约字段：

```go
package conversation

import (
	"context"
	"log/slog"
	"time"

	"github.com/golemwx/sdk/session"
	messagetype "github.com/golemwx/sdk/types/message"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Handler 声明由 SDK 注入的租约能力
type Handler struct {
	Sessions session.Ability // 当前连接所属插件的租约入口
}

// Metadata 提供固定插件身份
func (instance *Handler) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "conversation", Name: "会话示例"}
}

// Start 按消息方向对联系人或整个群申请五分钟租约
func (instance *Handler) Start(ctx context.Context, source *messagetype.Message) (*sessiontype.Lease, error) {
	target := source.GetSender().GetUsername()
	if source.GetDirection() == messagetype.DirectionOutbound {
		target = source.GetReceiver().GetUsername()
	}
	if target == "" {
		return nil, status.Error(codes.InvalidArgument, "缺少来源联系人")
	}

	return instance.Sessions.Acquire(ctx, target, 5*time.Minute)
}

// Renew 从当前时间重新设置五分钟有效期
func (instance *Handler) Renew(ctx context.Context, id string) (*sessiontype.Lease, error) {
	return instance.Sessions.Renew(ctx, id, 5*time.Minute)
}

// Finish 主动结束会话，不触发到期回调
func (instance *Handler) Finish(ctx context.Context, id string) error {
	return instance.Sessions.Release(ctx, id)
}

// OnLeaseExpired 在原租约已移除后记录专属到期通知
func (instance *Handler) OnLeaseExpired(ctx context.Context, lease *sessiontype.Lease) error {
	slog.InfoContext(ctx, "会话租约到期", "lease_id", lease.GetID(), "target", lease.GetTarget())
	return nil
}
```

自然到期时，服务集先删除租约并释放独占资格，再在锁外调用原插件的 `plugin.LeaseExpirationHandler.OnLeaseExpired(ctx, lease)`。回调可重新申请，但此时其他插件也能申请，通知不保留排他资格。该回调通过专属 RPC 投递，不属于 `Subscriptions`，也不混入普通消息队列、观察者或消费者链。

到期通知采用 best effort：原插件仍可用且实现该接口时，使用最多 10 秒的通知 context；失败只记录日志，不重试。未实现接口仍会正常释放到期租约。主动 `Release`、禁用、卸载、配置重载、关闭或断连导致的清理不发送到期通知，也不保留租约供重新启用后恢复。

租约只影响有明确会话的事件消费者，具体载荷到会话的映射见第 7 节。frame 路由可以查询 `services.SessionHolder(target)`，返回持有插件 ID，无有效租约时为空字符串。即使路由层没有提前查询，`Client.Consume` 也会在自身 RPC 前过滤；观察者和命令仍按原有入口执行。全局消费者链、订阅与优先级规则仍由 frame 路由协调。

## 14. 全局插件能力

调用插件声明导出字段 `Caller capability.Ability`，提供插件实现 `plugin.CapabilityProvider` 的两个方法：

```text
Capabilities() []*capabilitytype.Spec
OnCapability(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error)
```

`Spec` 的 `Name` 是全局能力名，`Description` 用来说明用途和载荷格式约定。同一插件不能声明空名称或重复名称。声明在启动时固定，frame 从插件描述自动建立索引，无需额外注册每个能力。

以下提供者可作为独立插件模块的 `main.go`，通过 `text.upper` 能力处理 `text/plain` 字节载荷：

```go
package main

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"github.com/golemwx/sdk/plugin"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// upperProvider 提供全局文本转换能力
type upperProvider struct{}

// Metadata 指定固定身份与能力冲突时的优先级
func (instance *upperProvider) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "text-upper", Name: "大写转换", Priority: 10}
}

// Capabilities 声明能力名称及请求和结果的格式约定
func (instance *upperProvider) Capabilities() []*capabilitytype.Spec {
	return []*capabilitytype.Spec{
		{Name: "text.upper", Description: "以 text/plain 接收 UTF-8 文本并返回大写文本"},
	}
}

// OnCapability 校验格式后返回带格式标识的结果
func (instance *upperProvider) OnCapability(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	if request.GetFormat() != "text/plain" {
		return nil, status.Error(codes.InvalidArgument, "仅支持 text/plain")
	}

	return &capabilitytype.Result{
		Format:  "text/plain",
		Payload: []byte(strings.ToUpper(string(request.GetPayload()))),
	}, nil
}

// main 启动能力提供者并报告启动失败
func main() {
	if err := plugin.Serve(&upperProvider{}); err != nil {
		slog.Error("插件启动失败", "error", err)
		os.Exit(1)
	}
}
```

以下独立文件展示调用方的注入字段和调用预算。它可以作为另一个插件的实现类型，业务回调调用 `Uppercase`；调用方与提供者必须通过同一个共享 `Services` 连接并已启用：

```go
package textclient

import (
	"context"
	"time"

	"github.com/golemwx/sdk/capability"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	eventtype "github.com/golemwx/sdk/types/event"
	plugintype "github.com/golemwx/sdk/types/plugin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Client 声明通过当前插件连接注入的调用能力
type Client struct {
	Caller capability.Ability // 按全局名称调用其他插件
}

// Metadata 使用不同于提供者的插件身份
func (instance *Client) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "text-client", Name: "文本调用示例"}
}

// Uppercase 在调用方五秒预算内请求全局文本能力
func (instance *Client) Uppercase(ctx context.Context, text string) (string, error) {
	requestContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	result, err := instance.Caller.Call(requestContext, &capabilitytype.Request{
		Name: "text.upper", Payload: []byte(text), Format: "text/plain",
	})
	if err != nil {
		return "", err
	}
	if result.GetFormat() != "text/plain" {
		return "", status.Error(codes.Internal, "能力结果格式不符合约定")
	}

	return string(result.GetPayload()), nil
}
```

`Request` 只包含 `Name`、`Payload`、`Format`，不由调用方指定提供者或伪造插件身份。`Result` 包含 `Payload`、`Format`。请求和结果都必须有非空格式标识，实际编码、解码与业务校验由双方按约定完成。`capability.MaxPayloadBytes == 4 << 20`，请求和结果的 `Payload` 各最多 4 MiB，超限返回 `codes.ResourceExhausted`；结果为 nil 或缺少格式返回 `codes.Internal`，有格式标识的空载荷允许传递。

Frame 宿主可通过 `frame.Services.CallCapability(ctx, request)` 按全局能力名调用同一 Hub 索引中的胜者。该入口不绑定插件调用者身份；普通插件仍应使用注入的 `capability.Ability.Call`，由 SDK 绑定真实调用者并执行调用者启用和禁止自调用检查。两种路径共用固定胜者、提供者启用状态、超时、上下文取消和载荷限制。

全局同名能力按 `Metadata.Priority` 数值从小到大选择唯一胜者，相同时按插件 ID 字符串稳定排序，冲突通过 `slog.Warn` 记录。索引依据已连接插件的固定声明建立，胜者禁用、重载或断连后不可用时返回 `codes.FailedPrecondition`，不临时切换到次优提供者；连接由 `Close` 移除后重建索引。调用失败不会自动换提供者或重试。

禁止通过全局路由调用当前插件自身的能力，返回 `codes.InvalidArgument`；有内部复用需求时直接调用自己的业务函数。`Client.Capability` 是 SDK 转发到已选提供者的入口，普通插件调用应使用注入的 `capability.Ability.Call`。能力回调与其他业务入口一样参与启用状态检查和在途调用排空。

## 15. 查阅实现

| 需求 | 当前源码 |
| --- | --- |
| 插件公开接口 | [plugin/interfaces.go](../plugin/interfaces.go) |
| 配置构造、Snapshot、Update | [plugin/config.go](../plugin/config.go)、[plugin/config_codec.go](../plugin/config_codec.go) |
| 字段发现与注入 | [plugin/inject.go](../plugin/inject.go) |
| 生命周期与配置应用 | [plugin/runtime.go](../plugin/runtime.go)、[plugin/lifecycle.go](../plugin/lifecycle.go) |
| 插件启动 | [plugin/serve.go](../plugin/serve.go) |
| frame 共享服务、回调与控制调用 | [frame/services.go](../frame/services.go)、[frame/callbacks.go](../frame/callbacks.go)、[frame/client.go](../frame/client.go) |
| frame 主进程部署实例锁 | [frame/lock.go](../frame/lock.go) |
| 联系人与整群租约接口及数据 | [session/ability.go](../session/ability.go)、[proto/types/session/session.proto](../proto/types/session/session.proto) |
| 全局能力接口及数据 | [capability/ability.go](../capability/ability.go)、[proto/types/capability/capability.proto](../proto/types/capability/capability.proto) |
| 外部插件使用夹具 | [frame/testdata/plugin/main.go](../frame/testdata/plugin/main.go) |
| 命令描述与 Run 绑定 | [internal/command/set.go](../internal/command/set.go) |

[SDK 目录结构与代码组织设计](SDK目录结构与代码组织设计.md) 和 [SDK 实现方案](SDK实现方案.md) 保留目标架构与分阶段说明，其中的未来包、旧代码问题和实施待办不应直接视为当前公开 API。实际接入以本指南和现有源码签名为准。
