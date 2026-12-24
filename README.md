# Golem SDK

Golem SDK 为插件与 frame 提供公开 Go API 和跨进程数据契约，内部使用 HashiCorp go-plugin 与 gRPC 完成双向通信。插件只依赖 SDK 的公开包，不依赖 golem-core，也不需要直接使用内部 RPC 类型。

以下是无配置、无业务能力依赖的最小插件，保存为独立插件模块的 `main.go`：

```go
package main

import (
	"log/slog"
	"os"

	"github.com/golemwx/sdk/plugin"
	plugintype "github.com/golemwx/sdk/types/plugin"
)

// hello 提供最小插件声明
type hello struct{}

// Metadata 返回启动时固定的插件身份
func (instance *hello) Metadata() *plugintype.Metadata {
	return &plugintype.Metadata{ID: "hello", Name: "入门插件"}
}

// main 启动插件并将启动错误转换为非零退出状态
func main() {
	if err := plugin.Serve(&hello{}); err != nil {
		slog.Error("插件启动失败", "error", err)
		os.Exit(1)
	}
}
```

## 开始使用

当前 `go.mod` 要求 Go `1.27.3`。

```powershell
go mod init example.com/golem-plugin-hello
go get github.com/golemwx/sdk
```

放入上述 `main.go` 后，整理依赖并构建：

```powershell
go mod tidy
go build -o hello.exe .
```

需要联调 SDK 工作区中的未发布修改时，可额外使用本地 `go.work` 或 `replace`；公开构建以固定依赖的独立验证为准。完整初始化顺序是 `Open → Initialize → 配置检查与安装（有配置时）→ Load → Enable`。`Open` 启动进程，内部自动 `Describe` 并登记共享服务，但不加载或启用业务；之后公开的 `Describe` 返回缓存声明的独立副本，不重复 RPC。

[SDK 使用指南](docs/SDK使用指南.md) 包含可组合使用的插件示例、frame 初始化示例，以及配置保存、资源重载和路由职责的详细说明。

## 已实现的公开入口

| 包 | 用途 |
| --- | --- |
| `plugin` | 插件接口、两组可选生命周期、事件订阅、结构体命令、配置、`CapabilityProvider`、`LeaseExpirationHandler`、`Serve` |
| `frame` | `NewServices` 创建共享服务集，`Open(ctx, path, services, callbacks)` 连接单个插件，`Client` 完成控制调用和业务投递，`AcquireInstanceLock` 获取 frame 实例锁 |
| `business/message` | 消息发送、撤回的 `Ability`，以及现有消息类型变量 |
| `business/cdn` | 文件、图片、视频 CDN 流式上传与下载能力 |
| `business/contact` | 联系人查询、备注、黑名单、删除及管理员查询的 `Ability` |
| `business/chatroom` | 群聊查询与管理的 `Ability` |
| `business/favorite` | 收藏空间查询、收藏内容同步与管理的 `Ability` |
| `business/label` | 联系人标签查询与管理的 `Ability` |
| `business/miniapp` | 小程序登录、数据、手机号、头像和授权的 `Ability` |
| `business/moments` | 朋友圈查询、发布、互动和管理的 `Ability` |
| `business/official` | 公众号关注、授权和文章操作的 `Ability` |
| `business/payment` | 银行卡、收款和红包操作的 `Ability` |
| `business/user` | 当前账号资料、安全、二维码和运动上报的 `Ability` |
| `session` | `Ability.Acquire`、`Renew`、`Release` 管理当前插件的联系人或整群租约 |
| `capability` | `Ability.Call` 按全局名称调用其他插件能力，`MaxPayloadBytes` 限制载荷大小 |
| `types/plugin`、`types/command` | 元数据、订阅、命令描述与调用输入 |
| `types/event`、`types/system` | 通用 Event oneof 与机器人生命周期载荷 |
| `types/message`、`types/contact`、`types/chatroom` | 消息、联系人和群组公共数据 |
| `types/favorite`、`types/label` | 收藏与联系人标签公共数据 |
| `types/miniapp`、`types/moments`、`types/official`、`types/payment`、`types/user` | 小程序、朋友圈、公众号、支付和当前账号公共数据 |
| `types/session`、`types/capability` | `Lease` 及能力声明 `Spec`、请求 `Request`、结果 `Result` |
| `topic` | 带模块前缀的消息、系统、联系人、群主题常量与层级匹配 |

配置句柄可以匿名嵌入，也可以放在导出的命名字段中，每个插件最多一个。`NewConfig` 返回错误，默认模板可以尚未满足 `required`，但首次正式安装仍必须通过校验。`Snapshot` 是独立工作副本；持久化修改应使用 `Update`。有变化的 `Update` 成功只表示保存完成且应用已受理，应用结果由 frame 后台任务报告。

命令通过 Kong 结构体标签声明，`Run` 可以绑定调用 context、插件实例和 `*types/command.Invocation`。`owner` 身份由 frame 确认，SDK 在执行命令前检查范围。词法解析仅在 SDK 内部使用。观察与消费统一使用 `*types/event.Event`，消息、系统、联系人和群载荷通过 oneof 提供，消费链排序与继续策略由 frame 实现。订阅 `topic.MessageAll` 会覆盖所有消息子主题，多条重叠订阅在同一模式只投递一次。

消息能力提供 `Send` 和 `Revoke`。引用回复在 `Message.Quote` 中复用 `Message` 承载被引用原消息元数据：文本引用需填写完整元数据，`Quote.Type.Code`、`Quote.ID`、`Quote.Content`、`Quote.Timestamp` 对应原消息 `type`、`new_id`、`content`、`create_time`，`Quote.Sender.Username` 对应 `fromusr`，`Quote.Member.Username` 对应 `chatusr`，`Quote.Sender.Nickname` 对应 `display_name`；现有结构不承载 `Source`。图片、视频和表情引用回复仍只使用 `Quote.ID` 作为 Core 的 `referID`。拍一拍使用 Message.data 的 Pat 分支，通过同一个 Send 发送并返回 Receipt，目标会话填写 Receiver，被拍用户填写 Pat.To。SDK 只检查发送消息结构是否存在；引用元数据、来源会话、拍一拍和撤回目标等平台业务参数由下游 Core 校验，SDK/RPC 负责透传参数和错误。服务端消息 ID 统一使用 uint64。具体用法见 [SDK 使用指南](docs/SDK使用指南.md)。

收藏能力的标识、分享接收者和 CDN 摘要等平台业务参数由下游 Core 实现校验，SDK/RPC 保留传输结构并透传请求与业务错误。

frame 启动时调用一次 `NewServices(implementations ...any) (*Services, error)`，传入实际实现的 CDN、消息、联系人、群、收藏、标签、小程序、朋友圈、公众号、支付和当前账号十一类业务接口，再把同一个服务集传给所有插件的 `Open`。方法名与签名互不冲突的业务接口可以由同一个对象实现；`moments.Ability` 与 `user.Ability` 的 `SetPrivacy` 签名不同，必须拆分为不同对象。服务集自动管理全局能力索引与会话租约。每个连接的 `Callbacks` 只包含 `SaveConfig`、`BeforeApply`、`AfterApply`。

插件业务能力只覆盖 frame 已接入 Core 的公开业务域。`login`、`sync`、`report` 是 frame 自身生命周期或内部链路，不声明为插件能力；插件通过生命周期和事件订阅获得所需状态与消息，不直接启动登录、同步或上报服务。业务域已有的 `Favorite.Sync`、`Moments.Sync` 是分页查询方法，不是独立的 `sync` 服务能力。`about`、`keeper`、`verify` 等 Core 内部服务也不对外声明。

租约以联系人 username 为目标，群租约覆盖整个群，不按发言成员拆分。插件必须显式续期，不能续期或释放其他插件的租约。`Client.Consume` 从消息、撤回、拍一拍或群载荷提取实际会话，在 RPC 前过滤其他租约持有者；系统和联系人事件没有聊天会话，正常消费。frame 路由也可查询 `Services.SessionHolder`，观察者与命令不受影响。自然到期先移除租约，再尽力调用原插件的 `OnLeaseExpired`，失败记录日志且不重试；主动释放、禁用、卸载、重载和断连清理不发送到期通知。

全局能力通过 `CapabilityProvider` 声明和处理，调用时提交 `Name`、`Payload`、`Format`。同名能力按 `Metadata.Priority` 数值从小到大、同值按插件 ID 稳定排序，冲突写入警告日志。胜者未启用时返回 `codes.FailedPrecondition`，不切换到其他提供者；移除连接后重建索引。禁止经路由调用自身能力，请求和结果载荷各不超过 4 MiB，均须提供格式标识。

跨进程错误使用 gRPC `codes`、`status`，通过 `status.Code(err)` 判断，包括取消与超时。调用预算由调用方 context 决定；内部能力转发有 30 秒兜底，到期通知有 10 秒兜底。插件日志汇入 frame 已配置的 `slog`。

插件子进程工作目录继承 frame 的启动工作目录，实例锁位于该目录下的隐藏 `.run/plugin-<ID>.lock`。frame 主进程通过 `frame.AcquireInstanceLock() (io.Closer, error)` 获取同目录下的 `.run/frame.lock`，只在启动时获取一次，不能在每次 `Open` 时获取。SDK 不提供业务启动参数、附加环境变量或自定义目录等进程选项。

SDK 已提供单插件连接和跨连接共享服务。普通消息队列、插件管理器、目录扫描、全局消息与命令路由、配置文件组织、监听和应用状态展示由 frame 仓库负责，接入进度以该仓库实际代码为准。配置应用失败不会自动回滚。独立消费模块的接入方式可参考 [插件测试夹具](frame/testdata/plugin/main.go)。

## 文档与维护

- [SDK 使用指南](docs/SDK使用指南.md)：以当前实现为依据的接入说明
- [SDK 目录结构与代码组织设计](docs/SDK目录结构与代码组织设计.md)：架构目标和职责划分
- [SDK 实现方案](docs/SDK实现方案.md)：分阶段实施与验收计划

修改 SDK 时应在本仓库核对 `go.mod`、公开签名与示例，格式化 Go 文件并执行对应验证。生成代码通过仓库的生成流程维护，不手工修改。普通代码改动的完整验证命令为 `go test ./...`，本机不运行 race 检查。

## 许可证

许可证全文见 [LICENSE](LICENSE)，采用 GNU GPL v3。
