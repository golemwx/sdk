# SDK 实现方案

本文按 2026-11-16 确认的需求编写，并于 2026-12-02 按当前 SDK 实现复核，是 SDK 重构的执行说明。先阅读 [SDK目录结构与代码组织设计](SDK目录结构与代码组织设计.md)，本文负责把已确定的设计拆成可验证的阶段。阶段 0 至 9 已落地，包含整群租约与全局插件能力调用；阶段 10 列明 frame 应用的接入职责，其实现进度以 `golem-frame` 仓库为准。实际接入方式见 [SDK使用指南](SDK使用指南.md)。

## 1. 实施边界

- 本方案的代码实施范围是 `golem-sdk` 独立仓库，不在聚合工作区根目录运行 Git 命令
- SDK 仓库的现有代码和工作区状态可能包含用户的未提交改动；每个 agent 开工前先在 `golem-sdk` 检查 `git status --short`，理解相关文件状态后再编辑
- 不使用 `git reset`、`git checkout` 等命令覆盖已有改动，不创建提交、分支或标签
- 不读取 `golem-core/data`，不修改其他子仓库
- 生成代码只通过 Buf 生成，不能手工修改 `.pb.go`
- 实现按阶段顺序推进；同一阶段若改 proto、公共 Go API 和生成代码，保持单一编辑责任，避免多人同时覆盖
- 每阶段只完成列明的范围和必须的测试；发现本方案与现有接口冲突时，先更新文档并解释具体冲突，再继续
- 不增加业务能力授权；不增加 frame 的授权管理；保留命令 `owner/user` 执行范围
- `business` 只放对应 core 平台业务的能力；会话租约与插件间调用分别放根级 `session`、`capability`
- frame 侧 SDK 的公开包叫 `frame`，不得继续新增 `host` 包
- 配置句柄既可匿名嵌入，也可作为导出命名字段；两种形式都由 SDK 自动发现

## 2. 阶段总览

| 阶段 | 目标 | 主要交付 |
| --- | --- | --- |
| 0 | 建立实施基线 | 仓库状态记录、当前代码与目标差异确认 |
| 1 | 冻结并生成协议契约 | 公共数据 proto、RPC proto、Buf 生成结果 |
| 2 | 建立公开 Go API | `business`、`plugin`、`frame` 核心契约，分词只在 internal |
| 3 | 实现配置句柄和配置语义 | 默认模板、严格解码、校验、Snapshot、Update |
| 4 | 实现结构体发现与注入 | 能力注入、匿名/命名配置发现、Describe 汇总 |
| 5 | 实现插件运行时与生命周期 | 单实例运行时、Load/Enable/Disable/Unload、排空 |
| 6 | 实现事件和命令处理 | Observe/Consume、消费链语义、Kong 命令描述与执行 |
| 7 | 完成双向传输与业务包装 | go-plugin 配对、业务 RPC 适配、公开 `frame` API |
| 8 | 完成 SDK 外部边界验收 | 外部插件和 frame 视角的编译及端到端测试 |
| 9 | 完成会话与能力调用 | 整群租约、显式续租、专属到期通知、全局能力名映射 |
| 10 | frame 仓库接入 | 在 `golem-frame` 按 SDK 契约接入，不属于 SDK 仓库提交 |

阶段 1 到 9 是当前 SDK 交付；根级 session/capability、公共 proto、专属回调及 frame 进程内共享状态均已建立。阶段 10 复用 SDK 的共享服务，不再在 frame 应用中重复建立租约表或能力索引。

### 阶段之间怎样保持可验证

阶段表示实现依赖顺序，不要求先创建全部目录与空接口。改动 proto、接口或目录后，允许在同一阶段最小调整直接调用者，保持模块可编译；这些修改必须在交接中列出，不顺带实现下一阶段业务。

尚未接线的管理操作不能返回成功或使用 `panic("implement me")`；内部适配可以返回现有 `Unimplemented` 分类并明确标为未交付，到对应阶段再替换为真实实现。阶段 8 的最终验收不允许已列入核心交付的功能仍依赖这类占位行为。

阶段 2 的公开 API 和阶段 3 的保存回调可以通过私有函数参数、直接 handler 和测试 stub 验证。阶段 7 再接入真实 RPC，前面的阶段不为测试另建通用容器。阶段 4 汇总的命令 schema 校验在阶段 6 Kong 实现后完成；阶段 4 先完成字段和其他声明的检查，不凭空手写一套命令解析器。

### 初始化与配置应用的控制分工

| 操作 | 调用方 | SDK 内部行为 | 成功返回表示 |
| --- | --- | --- | --- |
| Describe | frame | 读取并返回公共 Descriptor | 声明有效，不表示插件已加载 |
| Initialize | frame | 建立实例专属的反向调用绑定并注入能力 | 能力可以被后续回调使用，不调用生命周期 |
| CheckConfig | frame | 解码、补默认值、比较及校验完整候选段 | 未变化或校验通过，不修改运行配置 |
| ApplyConfig | frame 控制流程 | 首次安装配置，或排空后重载现有实例 | 本次应用已完成，失败返回具体阶段 |
| Update | 插件业务代码 | 构造候选、校验、调用 frame 保存回调 | 保存完成且应用已受理，不保证已经应用成功 |
| 配置保存回调 | 插件 SDK | frame 只写本插件段并安排控制任务 | 不同步等待 ApplyConfig，允许当前业务回调退出 |
| CancelConfig | frame SDK 内部 | 释放匹配候选的更新占位，不替换正式配置 | 应用失败后可再次 Update，不回滚文件 |

`CheckConfig` 的未变化结果以结构值及“是否存在正式配置”为依据。`ApplyConfig` 始终保留解码校验边界；首次安装不触发生命周期，之后由 Load/Enable 启动；已加载插件的应用执行卸载与加载流程。frame 应用失败后不得把“保存成功”显示成“应用成功”。

没有配置句柄时，Descriptor 的 `has_config` 为 false，frame 跳过配置检查与安装，Initialize 后直接 Load。未声明配置却收到配置输入时返回明确错误，不创建隐含的空配置句柄。

### 当前实现与验收记录

| 范围 | 已落地内容 | 验证入口 |
| --- | --- | --- |
| 阶段 0、1 | 基线检查、公共 proto、控制/业务 RPC、Buf 生成 | Buf lint/generate、模块编译 |
| 阶段 2、4 | 公开接口、命名/匿名能力与配置发现、Describe | `plugin/inject_test.go`、独立消费模块构建 |
| 阶段 3 | 严格 TOML、默认模板、标签与自定义校验、Snapshot、Update | `plugin/config_test.go` |
| 阶段 5 | 两组生命周期、真实回调排空、禁用态重载、失败关闭入口 | `plugin/runtime_test.go`、真实子进程测试 |
| 阶段 6 | 统一 Event oneof、业务事件载荷、层级订阅、双模式入口、Kong schema/执行、选中路径参数校验、管理员范围、分词 | `topic/topic_test.go`、`plugin/runtime_test.go`、`frame/events_test.go`、命令测试 |
| 阶段 7、8 | 双向 RPC、普通与流式 RPC 错误保护、CDN 流式媒体上传和下载、单实例锁、frame API、异步配置应用、公开边界 | `frame/client_test.go`、`internal/business/cdn/client_test.go`、`internal/transport/plugin_test.go`、`internal/fault/errors_test.go` |
| 阶段 9 | 整群租约、显式续期、专属到期通知、跨插件能力调用 | `internal/framework/hub_test.go`、`plugin/framework_test.go`、双进程端到端测试 |

消息契约已补齐引用回复与拍一拍：Message.Quote 直接复用 Message 并移出正文 oneof，移除独立 Quote 类型；文本、表情、图片、视频可同时携带引用。所有服务端消息 ID 统一为 uint64，包括记录条目和关联事件、CDN 结果；本地 ID 和字符串业务标识保留各自类型。拍一拍收发统一使用 Message.data 的 Pat 分支，System 内移除 Pat；发送以 Receiver 和 Pat.To 指定会话和被拍用户，通过统一 Send RPC 返回公共 Receipt，接收以 Message.Pat 填充已知会话与参与者。消息服务边界测试覆盖四类引用、空引用与拍一拍业务参数透传、最大 uint64 ID 和下游业务错误；nil Message 仍在结构边界拒绝。Core 已有的引用、拍一拍和撤回目标等业务校验不在 SDK/RPC 重复实现。事件测试验证引用不影响当前会话的租约筛选；真实插件测试验证通过 Send 发送拍一拍并取得回执。frame 负责映射 core SendQuote/QuoteReference、referID 和拍一拍接口，不在 SDK 内引入 core 依赖。

SDK 能表达引用不等于下游每种正文都支持引用。Core 文本引用接口已同步为 SendQuote(ctx, receiver, content, service.QuoteReference)，HTTP JSON 从顶层 refer_id 改为嵌套 refer 对象；图片、视频和表情接口仍使用 referID。SDK 采用最小兼容方案，不新增 protobuf 字段、RPC 或 wire 结构，复用 Message.Quote 现有字段承载原消息元数据：Quote.Type/ID/Content/Timestamp 对应 type/new_id/content/create_time，Quote.Sender.Username 对应 fromusr，Quote.Member.Username 对应 chatusr，Quote.Sender.Nickname 对应 display_name；现有结构不承载 Source，不新增或伪造该字段。文本带 Quote 时 Frame 调用 SendQuote 并传入完整原消息元数据；表情、图片和视频引用回复仍只把 Quote.ID 映射为 referID，不要求完整元数据，也不为引用额外下载重传。Frame 不支持引用的正文组合必须明确返回错误，不得丢弃引用后发送普通消息。文本零引用 ID、缺字段、类型不支持、来源会话不匹配和显式 TypeQuote 缺少 Quote 等由 Core 校验，SDK/RPC 不重复设门槛；表情显式 Quote.ID=0 由共享 host 拒绝，因为 Core SendEmoji 将 referID=0 解释为不引用，没有 Quote 的普通表情仍传零。类型、RPC 与事件测试覆盖完整 Quote 经 protobuf/gRPC 不丢字段以及引用不改变当前消息租约筛选。

Favorite RPC 透传收藏 ID、分享接收者和 CDN 资源标识/摘要等 Core 业务参数；对应错误测试分别通过公开 client 和直接 RPC 验证请求到达下游及 gRPC status 保留。nil 结果等 RPC 契约检查继续留在 SDK。

`frame/client_test.go` 在临时独立模块中构建真实插件子进程，同时编译公开 frame 入口，并确认直接导入 SDK `internal` 会失败。夹具位于 `frame/testdata/plugin/main.go`，只使用公开 SDK API。它验证配置命令不会等待自身结束而死锁、应用前失败会释放占位、加载失败关闭业务入口、禁用插件重载后仍禁用，以及同 ID 进程不能重复启动。临时模块和二进制不写入仓库。

事件回调通过测试消息原文回报完整 Event，宿主使用 `proto.Equal` 分别验证观察和消费回调收到的数据，覆盖共同字段、FieldMask、成员票据、来源消息 ID、撤回与拍一拍载荷。`frame/events_test.go` 为每个子测试设置独立调用预算，channel 收发监听 context；队列已满时的取消路径也有对应测试。故障注入验证漏投递会在预算内报错，事件载荷丢失会使真实插件测试失败。

实现阶段允许聚合小文件：`internal/plugin/server.go` 同时承载 handler 接口及两类 RPC 适配；分词只供 SDK 使用，位于 `internal/command/lexer.go`，没有公开 `command` 包。错误直接使用 gRPC codes/status，旧 errors.proto、sdk.Error/Category、internal/rpcerror 及 Buf 根包例外已删除；internal/fault 仅处理上下文错误和回调 panic，不维护错误码对照表。配置正式值以私有规范 TOML 保存，只有加载周期的 Snapshot 保留可直接访问的类型值。能力发现与注入共用固定类型映射，新增能力不分别扩展布尔判断和 switch。

当前通用事件使用 types/event.Event，Data oneof 覆盖消息、系统、联系人和群载荷；topic 包统一主题常量与层级匹配。已有 SDK 投递入口支持所有事件的观察和消费，有实际会话的消费按租约筛选，无会话的系统、联系人事件正常消费。消费者链的排序/终止、观察者调度、事件生产与缓存确认、全局命令冲突、配置文件监听及 plugins/config.toml 保存归阶段 10。租约到期通过专属 RPC 通知 OnLeaseExpired，不混入广播事件。全局能力索引与租约事实在 SDK 的共享 frame.Services 中，由 frame 应用直接复用。

验证使用 Go 1.27.3、`GOWORK=off`，执行手写 Go 的 gofmt、Buf 格式与 lint/generate、`go test ./...`、`go vet ./...`。按项目要求不运行依赖 GCC 的 race 检查。

## 3. 阶段 0：基线与差异盘点

### 前置条件

确认当前工作目录是 `golem-sdk`，读取适用的 `AGENTS.md` 与文档，不读取核心数据目录。

### 实施步骤

1. 在 SDK 子仓库查看 `git status --short`，标出已存在的用户改动；不把它们误当成新任务产物
2. 检查 `go.mod`、Buf 配置、proto 文件、生成代码的 `go_package` 和当前公开包
3. 对照《SDK目录结构与代码组织设计》记录源文件和目标职责的映射
4. 确认 Go 版本为 `1.27.3`，SDK 可使用 `GOWORK=off` 单独验证
5. 记录当前测试是否存在。协议、会话、并发和命令身份边界的行为按项目要求补充针对性测试，不为简单搬文件编写镜像测试

### 完成条件

- 实施者知道哪些文件已经被用户改动
- proto 生成工具可用；若工具不可用，先报告具体缺项，不手改生成文件
- 阶段 1 的契约不会覆盖未理解的工作区改动

## 4. 阶段 1：协议契约与 Buf 生成

### 目标

先确定插件、frame 真正交换的业务数据和 RPC 外壳，避免 Go 包围绕临时 proto 反复迁移。

### 文件范围

- `proto/types/plugin/plugin.proto`
- 新增 `proto/types/command/command.proto`
- 需要的公共事件、会话、跨插件调用类型只在语义已确认时添加
- `proto/internal/rpc/plugin/plugin.proto`
- `proto/internal/rpc/frame/frame.proto`，仅放插件到 frame 的反向调用服务
- 现有 `proto/internal/rpc/message`、`contact`、`chatroom` 中与公开业务接口对应的服务
- `buf.yaml`、`buf.gen.yaml`，以及 Buf 生成出的目标文件

### 契约设计步骤

1. 公共 `types/plugin` 定义插件元数据、订阅模式、订阅条目和完整 `Descriptor`；通用 Event 位于 `types/event`，机器人系统事件载荷位于 `types/system`
2. 元数据包含消费者链所需的优先级和继续链标记；不要保留“插件申请宿主业务能力权限”的字段
3. 插件间调用的 provider 描述及调用契约按阶段 9 的已确认规则实现，和宿主能力申请完全分开
4. 公共 `types/command` 定义命令树、节点、参数、owner/user 范围、调用输入中确实需要跨插件使用的字段
5. 将当前 RPC proto 中同时被 frame 和插件业务代码读取的数据搬到公共 `types`
6. RPC proto 只保留传输请求、响应、服务定义和连接阶段字段；可以直接引用公共 proto，不复制公共结构
7. 控制服务使用 `Initialize`、`Load`、`Enable`、`Disable`、`Unload`、`CheckConfig`、`ApplyConfig` 这些明确操作；内部 `CancelConfig` 只释放应用失败后的候选占位
8. 业务回调服务分别暴露 Observe、Consume、Command，不用一个模糊的事件处理响应承载不同模式
9. frame 提供给插件的消息、联系人、群等调用服务由 SDK 内部定义和包装；frame 的公开 Go 实现仍只依赖 SDK 的 `business` 接口
10. 检查所有 `go_package` 与生成目录，确保 RPC 生成到 `internal/rpc/...`，公共类型生成到 `types/...`
11. 执行 Buf 格式、lint、generate；确认生成差异只来自 proto 变更

### 重要边界

- `types/plugin.Descriptor` 是公开数据，不留在内部 RPC 包
- `types/command` 的 schema 是 frame 用来路由和检查命令范围的数据，不是 RPC 响应壳
- `message.Message`、联系人等直接从 `types` 引用
- RPC 中允许出现内部 broker、回调路由等 frame 不应直接构造的细节
- 不因目录预想而创建没有真实使用方的 session/capability proto 消息
- 删除过时的权限字段前，逐项确认它表示申请宿主能力，还是提供者能力/命令范围；后两者按设计保留
- 保留各 RPC 所属的嵌套 Request/Response 形式；无业务字段时声明空 Response，不使用 `google.protobuf.Empty`
- 消息撤回保留 `Revoke.Response` 中的 `code/message`，客户端检查非零状态；其他原有带状态响应也不因“没有返回值”而删除

### 测试与验收

- `task proto:format`、`task proto:lint`、`task proto:generate`
- `GOWORK=off go test ./...`
- 验证生成 Go import path 和 proto package 无意外交叉依赖
- 对公共 proto 字段采用新项目语义，不做老协议兼容迁移

### 阶段交接

交付 proto 变更列表、生成结果、命令、测试结果和未解决契约问题。没有明确 RPC 使用方的类型不要塞进 proto。

## 5. 阶段 2：公开 Go API

### 目标

让插件和 frame 可以只依赖公开 SDK 包编写，不导入 `internal`，也不暴露生成的 RPC 客户端。

### 文件范围

- `business/message/ability.go`
- `business/cdn/ability.go`
- `business/contact/ability.go`
- `business/chatroom/ability.go`
- `business/favorite/ability.go`
- `business/label/ability.go`
- `business/miniapp/ability.go`
- `business/moments/ability.go`
- `business/official/ability.go`
- `business/payment/ability.go`
- `business/user/ability.go`
- `internal/command/lexer.go`，不公开插件不使用的 Lex
- `plugin/interfaces.go`、`plugin/serve.go` 的公开签名
- 新增 `frame` 的初始公开 API
- `topic/*.go` 的模块前缀常量与 Match；错误使用标准 gRPC status

### 实施步骤

1. 清理业务包中的全局 `Instance`，能力以插件实例字段注入
2. 每个平台业务 Ability 的方法签名只用 context、标准库和 `types` 生成类型
3. 会话租约入口最终放根级 `session`；插件间调用入口最终放根级 `capability`，本阶段不创建猜测签名的空接口
4. 这两项是框架能力，不导入 `business`，也不假设 core 有租约或插件注册能力
5. 公开 `plugin` 包直接声明 Plugin、两组成对生命周期接口、Subscriber、Observer、Consumer、CommandProvider、CapabilityProvider 与 LeaseExpirationHandler
6. `OnLoad/OnUnload` 组成资源生命周期接口，`OnEnable/OnDisable` 组成运行启停接口；两对都可选，单边实现由启动校验报错
7. Observer 使用 `OnObserve(ctx, event)`；Consumer 使用 `OnConsume(ctx, event) bool`，业务错误由插件自行处理或记录
8. 保留 owner/user 命令范围，定义在公开 `types/command`，不要引回宿主能力权限 API
9. `plugin.Serve` 接收公开的 Plugin 类型，插件使用者不需要导入内部 runtime/RPC 类型
10. frame 包只提供单个插件进程的公开通信入口和所需启动选项，不实现插件目录扫描或全局插件管理器
11. 删除无实际调用用途的试写导出类型，避免把 RPC 辅助方法作为公共 API

### 命名建议

使用包名消除重复，例如 `message.Ability`、`session.Ability`、`capability.Ability`、`frame.Client`。不要出现 `business/session`、旧宿主入口名称或 `PluginMetadata` 这类重复包名概念。

### 测试与验收

- 各公开接口能以外部包形式实现
- 外部测试只导入 SDK 公开包，包含根级 session/capability 及对应公共生成类型
- 公共方法签名中不存在 `internal/rpc`、`go-plugin` 或 `kong` 类型
- `go test ./...`

## 6. 阶段 3：配置句柄和配置语义

### 目标

先完成配置的单进程语义，之后运行时和 RPC 只调用这套逻辑，不各自再解码或校验一次。

### 文件范围

- `plugin/config.go`
- `plugin/config_codec.go`
- `internal/validate` 中确有复用价值的校验实现
- 对应 `plugin/config_test.go` 和小型 TOML 测试夹具

### API 与数据

- `NewConfig[T](defaults T) (*Config[T], error)`，构造错误不能吞掉
- Config 保存私有默认模板、私有正式配置和公开 `Snapshot T`
- `Snapshot` 与内部配置、默认参数深度隔离；每次消息回调不深拷贝
- `Config[T]` 提供 `Update(ctx, mutate func(*T) error) error`
- Config 公开句柄可以匿名嵌入，也可以作为导出命名字段
- SDK 内部另有 `CheckConfig` 和 `ApplyConfig` 两种操作；不要让插件直接调用底层 apply

### 实施步骤

1. 约定支持的配置是 TOML 可表示的结构体纯数据；拒绝无法安全复制/序列化的结构
2. 构造时验证类型与默认模板可编码；默认模板允许缺少 `validate:"required"` 的业务值
3. 解码候选时先从独立默认模板生成候选，再严格覆盖收到的 TOML；拒绝未知字段
4. 对候选执行现有 validator 标签规则
5. 若具体配置类型有 `Validate() error`，在候选上调用，处理跨字段业务约束
6. 校验失败时返回脱敏、指向字段的错误，不输出密钥值
7. CheckConfig 不修改正式配置、Snapshot、默认值或文件
8. CheckConfig 对已有正式配置比较结构值；语义相同返回未变化，跳过生命周期
9. 初次运行没有正式配置时必须做实际配置校验，即使输入与含空白项的默认模板相同
10. Update 先短暂锁定更新状态，再在锁外复制正式值、运行 mutate、校验和调用 frame 保存回调
11. 从开始建立候选值到应用成功或失败的最终收尾期间保持“配置更新中”；并发或重入 Update 立即返回明确错误
12. 校验/保存失败释放更新占位，保持正式配置不变
13. Update 保存成功只表示已保存且应用受理；返回前不能等待当前业务回调结束
14. ApplyConfig 在生命周期排空阶段替换正式配置和 Snapshot；只有下一周期的 OnLoad 才能看到新 Snapshot
15. Snapshot 的结构体、指针、map、slice 等所有可变引用必须与私有配置深度分离
16. 自定义复制与等价比较只覆盖明确支持的配置值，不构建反射式任意对象图框架

非泛型运行时通过 `plugin` 包内私有 `configHandle` 接口使用泛型 Config[T]，接口只包含实际需要的默认模板、检查、安装和保存回调绑定方法。由 Config[T] 的私有方法实现；发现时检查字段的实际值是否满足该私有接口，不解析泛型类型名字符串。匿名与命名字段走同一条发现路径，不依赖插件实例提升出来的 Config 方法，避免命名字段无法工作。

Update 的占位只阻止新的更新发起者，不能拒绝 frame 对同一待应用候选的 ApplyConfig，否则正常命令更新会锁死。调用保存回调前先保留独立的候选输入；控制调用匹配该候选时继续执行，其他更新输入在当前任务完成前返回忙。阶段 7 接入 RPC 时验证这一时序，不引入版本号或候选合并协议。

配置采用严格、可复制的 TOML 结构体值：拒绝未导出字段、递归类型、非字符串 map 键、函数、channel、interface 等。显式给出的 map/slice 整体替换默认集合，显式空表可以清空默认 map；未给出的普通字段补默认值。Update 会验证候选在重新解码后仍保持相同含义，不能持久化的省略值在保存前报错，例如把具有非 nil 默认值的指针设为 TOML 无法表达的 null。

### 测试与验收

- 默认模板必填值为空时构造和 Describe 可成功；实际 Load 前检查失败
- 未知字段、错类型、字段校验、自定义校验均能返回可理解错误
- 缺失 TOML 字段使用默认值；有效字段正确覆盖默认值
- CheckConfig 不改变 Snapshot/config；相同值不会触发重载信号
- 修改 Snapshot 的嵌套 map/slice/指针不改变内部正式配置
- Update 从正式配置构造候选，不读取已被插件改动的 Snapshot
- 校验或保存失败时旧值仍然有效
- 两个并发 Update 中至多一个进入候选流程；拒绝路径不产生丢失更新
- 测试函数按项目规范添加中文注释

## 7. 阶段 4：字段发现、能力注入和 Describe

### 目标

在插件启动时验证结构体声明并记录注入位置，连接建立时一次注入能力客户端。

### 文件范围

- `plugin/inject.go`
- `plugin/describe.go` 或 `plugin/runtime.go` 中对应方法
- `plugin/inject_test.go`
- `plugin` 对公开 business Ability 的类型映射

### 能力注入规则

1. `Serve` 输入必须为非空指针，指向结构体
2. 仅扫描插件结构体的直接字段
3. 支持导出的命名字段和匿名嵌入接口字段
4. 能力字段按已注册的准确接口类型识别，不按字段名或方法名称猜测
5. 只构造并注入插件实际声明的客户端；未声明的能力不创建客户端
6. 同一能力重复声明时允许每个字段注入同一客户端实例
7. 字段不可导出、无法设置、能力类型没有实现或类型冲突时启动失败并指出字段
8. 不使用 `unsafe`，不递归任意嵌套结构，不扫描切片、map 中的对象
9. 注入一次后保持稳定，配置重载不更换能力客户端

### 配置句柄发现规则

1. 在相同的直接字段扫描中识别 SDK 的 `*Config[T]` 句柄
2. 同时支持匿名嵌入和导出的命名字段
3. 最多一个配置句柄；命名字段也必须导出
4. nil、未构造、多个配置句柄、非结构体 T 或不支持的字段类型均在 Describe 前报错
5. 记录实际字段位置；Snapshot 更新使用该句柄自身的配置 API，不通过 unsafe 写插件字段

### Describe 汇总规则

Describe 汇总元数据、订阅、命令 schema、配置默认模板、插件提供的能力描述及到期回调存在标记。不得汇总宿主能力字段，也不应因字段中声明 Message Ability 而上报权限。观察者和消费者的存在由订阅模式及启动接口检查确认，不另外维护冗余的 handler 列表。

元数据、订阅、命令、提供能力声明都在连接前可读，必须避免调用宿主能力。Descriptor 和 schema 用公共 proto 类型返回。

### 测试与验收

- 命名字段和匿名嵌入能力分别成功注入
- 未导出字段、nil 插件、nil 配置、重复配置、非结构体插件给出确定错误
- 匿名 Config 和导出命名 Config 都能发现、读取默认值、后续替换 Snapshot
- Descriptor 包含声明的订阅和命令，不含宿主能力权限清单
- 不触碰未导出的用户字段，不依赖 `unsafe`

## 8. 阶段 5：插件运行时与生命周期

### 目标

实现单个插件进程内唯一插件实例的状态转换；资源生命周期和启用生命周期分别管理。

### 文件范围

- `plugin/runtime.go`
- `plugin/lifecycle.go`
- `plugin/serve.go`
- `internal/plugin/handler.go`
- `internal/plugin/control_server.go`
- lifecycle 单元测试

### 实施步骤

1. 状态至少区分新建、已注入、已加载、已启用、已禁用、故障和已关闭；状态只表达真实可观察阶段
2. 运行时在插件包内持有公开 Plugin 实例；内部 RPC handler 使用自己定义的窄接口，不导入公开 plugin 包
3. `Describe` 可在 frame 能力注入前调用，只读取元数据、订阅、命令 schema 和默认配置模板
4. `Initialize` 是连接建立后的单次初始化操作：frame 通过 transport 提供反向调用端点或 broker；SDK 绑定该插件的 frame 回调客户端，发现并注入能力字段
5. `Initialize` 不携带配置、不调用生命周期；成功后 frame 依次调用 `CheckConfig(初始配置)`、`ApplyConfig(初始配置)`、`Load`，之后按启用状态调用 `Enable`
6. 两个 lifecycle 接口均可选；只实现成对接口的一边时启动检查失败
7. 已加载但禁用的插件保留 Load 资源；再启用只调用 OnEnable
8. Disable 可重复或根据状态返回明确的状态错误；Unload 在启用时先 Disable，再 OnUnload
9. OnUnload 后允许运行时再次 Load；彻底关闭进程和锁由 Close/Serve 生命周期表达，不冒充业务 Unload
10. 启用时创建可取消的生命周期 context；Disable 先 cancel，再等待 OnDisable 确认任务退出
11. 禁用/卸载清理回调用独立有界 context，不复用已取消 context
12. 业务入口采用短锁保护入口状态和在途调用计数；不持锁运行用户回调、RPC 或等待
13. 关闭入口后等待 Observe、Consume、Command、Capability、LeaseExpired 回调真实返回，再调用 OnDisable/OnUnload；所有入口共用真实在途计数
14. RPC 调用超时不能错误地把仍运行的 Go 回调从在途计数中移除
15. Plugin panic 只在受 SDK 调用的回调边界恢复并转成错误，不承诺捕获用户自行启动 goroutine 的 panic
16. 资源创建失败由 OnLoad 清理已建资源；SDK 记录失败状态，不自动回滚旧配置

### 测试与验收

- `Describe → Initialize → CheckConfig → ApplyConfig → Load → Enable` 顺序及各阶段失败时可调用的后续控制
- Initialize 只执行一次；重复初始化被明确拒绝
- 首次 ApplyConfig 只安装配置，不调用 OnUnload/OnLoad/OnEnable
- 没有配置句柄的插件跳过配置步骤；非法配置下发明确报错
- 生命周期调用顺序、重复启用/禁用、禁用态卸载、卸载后重载
- lifecycle 接口单边实现被拒绝
- OnEnable 后台任务收到取消并由 OnDisable 等待
- 在途调用存在时不提前执行 OnUnload
- 入口关闭后新调用被拒绝
- 调用超时但 handler 尚未退出时，排空继续等待 handler 真正返回
- 回调错误或 panic 不破坏状态机，不误报资源已成功加载
- 不运行 race 测试，按 AGENTS 规范通过 channel/等待通知控制并发用例

## 9. 阶段 6：事件和结构体命令

### 目标

将 Descriptor 声明转换为稳定路由契约，命令由 Kong 解析，事件按两类模式交给插件。

### 文件范围

- `internal/command`
- `plugin` 内部 Observer/Consumer/Command 调度适配
- `internal/plugin/business_server.go`
- 对应 proto 生成的 RPC handlers
- 命令和事件运行时测试

### 事件实施步骤

1. 启动时收集 `Subscriptions()`，检查主题非空、模式已知且与实现接口匹配
2. 允许一个插件对同一主题声明 Observe 和 Consume 两种订阅；同主题同模式重复项去重
3. Observe RPC 只调用 `OnObserve`；回调不返回业务错误，RPC 仍可报告运行时调用错误
4. Consume RPC 只调用 `OnConsume`，携带 handled；回调不返回业务错误，RPC 仍可报告运行时调用错误
5. frame 对所有业务事件先安排匹配观察者的独立投递，再仅对入站文本判断命令；其他事件按统一消费者链处理
6. 消费者排序 Priority 升序，同值按插件 ID 稳定排序
7. `handled && !Next` 只终止当前事件消费者链
8. `OnConsume` 返回 false 时继续；观察者回调结果不影响消费者链
9. 不为观察者增加持久化队列；队列容量和背压归 frame 决策

SDK 已落地的事件扩展包括：`types/event.Event`、`types/system`、联系人及群事件载荷、Message 内的 System/Revoke/Pat、Observe/Consume RPC 引用迁移、层级订阅和按实际载荷提取会话。没有新增公共 account、主题载荷校验或“通知只可观察”的限制。真实 RPC 编解码与租约测试在 `frame/events_test.go`，真实插件进程验证在 `frame/client_test.go`。原始输入归一化、缓存差异、登录阶段和 Stop 在 Disable 前的有界调度由 frame 仓库负责，详见 [事件主题与载荷设计方案](../topic/事件主题与载荷设计方案.md)。

### 命令实施步骤

1. 插件通过 `Commands() any` 返回 Kong 结构体根声明
2. SDK 启动时构造不可变 schema，验证名称、别名、参数、tag 和 owner/user 范围
3. Descriptor 只输出 SDK 公共 command schema 类型，不输出 Kong 节点
4. 对每次调用创建新的 Kong parser/context 和命令对象，避免共享参数写入
5. 解析器输出捕获在内存，不能写到插件通信 stdout/stderr，不能调用 os.Exit
6. 命令处理通过约定的 `Run(ctx, bindings...)` 参数注入 context、插件实例及小型回复接口
7. 明确分词规则，覆盖引号、转义、空参数和参数错误
8. 主命令重复在 frame 路由层按优先级选择；胜者保留完整命令树，别名加入冲突检测
9. 命令不存在时 frame 回复一次并结束，不投递普通消费者；观察者照常收到该消息
10. owner/user 检查在 frame 使用可信发送者身份完成，父命令限制不能被子命令放宽
11. 解析成功后使用同一 validator 校验根、父和叶子节点的普通参数标签，排除各节点子命令字段，未选兄弟不参与校验

### 测试与验收

- 同主题双订阅调用两种 handler，消费链终止仍不影响观察者
- Priority 顺序稳定，Next 与 handled/error 组合符合设计文档
- Kong 生成 schema 与真实解析一致，自动帮助和错误不污染 RPC 输出
- 并发调用参数值互相隔离
- 冲突/未知命令/owner 命令依契约响应
- Go 测试只验证 SDK 实际负责部分；frame 路由冲突在 frame 仓库测试覆盖

## 10. 阶段 7：业务 RPC、Transport 与 frame API

### 目标

完成插件到 frame、frame 到插件的双向通信封装，让两端都使用公开业务类型和公开 API。

### 文件范围

- `internal/transport`
- `internal/rpc/**` 生成代码
- `internal/business/message`、`cdn`、`contact`、`chatroom`、`favorite`、`label`、`miniapp`、`moments`、`official`、`payment`、`user`
- `internal/frame`
- `frame/client.go`、`frame/options.go`
- `plugin/serve.go` 与其内部装配

### 实施步骤

1. transport 只负责 go-plugin 握手、配对配置、broker、服务注册、连接关闭和单实例锁接线
2. 插件侧 `Serve` 暴露简单公开入口，不让插件传 `*go-plugin.ServeConfig` 或生成的 gRPC server
3. frame 侧公开入口统一放 `frame`，提供单插件进程的启动/连接及控制调用能力
4. 在 `internal/business/<name>` 实现公开 Ability 的 gRPC client 和 frame 提供业务实现的 gRPC server
5. 服务端将公共 protobuf message 直接传给 frame 能力实现，禁止手工构造平行的模型层
6. context、deadline 和取消在 RPC 边界一致处理，已分类的标准 gRPC status 直接保留，不做自定义 Encode/Decode
7. 配置保存由已认证连接关联到所属插件，接口不接受插件路径或任意插件身份参数
8. 所有连接和子进程均有明确的 Close；SDK 对 Close 错误按项目规范处理
9. RPC 服务注册使用显式构造参数，不通过 init 注册或包级可变全局存储实例
10. 单实例锁只服务已经确认的同插件单进程约束；锁文件路径和 frame 锁的具体位置不要混为一谈
11. 复用 go-plugin/gRPC 连接的并发能力，不添加未测量的连接池
12. 普通和流式服务端拦截器都在原处理 goroutine 中执行 `fault.Protect` 与 `fault.Status`，保留 go-plugin 的 TLS 选项；普通错误脱敏，标准 status 与 context 分类保留，panic 后服务继续可用。`internal/transport/plugin_test.go` 通过真实 bufconn RPC 分别覆盖 unary、客户端流上传和服务端流，且每次故障后确认三种入口仍可使用

### 异步配置应用的实际接线

`frame.Callbacks.SaveConfig` 只持久化本插件的完整配置段并返回；`frame.Client` 自己安排一个后台应用任务，先调用 `BeforeApply` 暂停路由，再执行 ApplyConfig，最后以 `AfterApply(error)` 报告结果。没有 AfterApply 时应用错误写日志。插件 Update 成功只能回复“已保存并受理”，最终应用失败要通过该回调反映到 frame 的日志和状态。

保存成功后，若 BeforeApply 或 ApplyConfig 失败，frame SDK 在独立有界的控制调用中发送内部 CancelConfig，避免候选占位永久阻止后续 Update。它只释放相同候选，不改文件、不恢复旧配置，也不能抢占仍在执行的控制回调。若无法释放，记录错误并由 frame 再次应用或关闭插件。手工调用 ApplyConfig 不触发这两个自动应用钩子，调用方自行暂停和恢复路由。

插件不接受业务启动参数和附加环境变量；frame 将插件子进程工作目录设为 frame 当前工作目录，插件锁固定为该目录下的 `.run/plugin-<id>.lock`，相对插件路径也基于此目录解析。Windows 使用文件锁并为 `.run` 设置隐藏属性，Unix 使用 flock 和点号目录，进程退出由系统释放，不通过删除锁文件抢锁。frame 自己的单实例约束在 frame 仓库实施，主进程启动时获取同目录下的 `.run/frame.lock`，不在每个插件连接上重复加锁。go-plugin 自身的握手及自动 TLS 环境由依赖内部管理，不属于用户可配置的业务环境变量。

### 测试与验收

- 使用最小子进程插件做启动、Describe、Initialize、配置检查与安装、Load/Enable、事件调用、关闭端到端测试
- frame 业务实现的 stub 验证请求到达和公共结果返回
- 断连、context deadline、plugin 退出、错误映射、Close/Wait 都有可诊断行为
- 子进程测试在退出前显式关闭客户端并等待进程结束
- Go 测试不依赖外部 core，不读取或创建核心 data

## 11. 阶段 8：SDK 外部边界验收与文档

### 目标

模拟 SDK 的真实消费者，确认 `internal` 没有泄漏到 API，也没有同模块测试才能通过的导入捷径。

### 实施步骤

1. 在 `plugin_test` 中验证导出字段、匿名能力、Config 匿名嵌入与命名字段的公开使用方式
2. 在 `frame_test` 中验证公开 `frame` 入口和 `business` 接口；这两类同模块外部包测试只验证公开使用体验，不能证明 internal 隔离
3. 在测试临时目录创建独立消费模块，使用不同 module path 和临时 replace 指向 SDK，设置 `GOWORK=off`，分别构建最小插件与 frame 使用方；消费者不得导入 SDK internal。可额外检查直接导入 internal 必须编译失败；不把临时模块或二进制留在仓库
4. 检查公开 API 文档、README、配置示例与最终签名一致
5. 清理旧的宿主业务权限文件/常量和元数据权限字段；保留命令 scope 与插件提供能力说明
6. 更新目录设计中的实际差异，避免目录图和真实代码不一致
7. SDK 子仓库执行 `gofmt`、`task proto:lint`、`GOWORK=off go test ./...`、`GOWORK=off go vet ./...`
8. 不执行 race 检查；对手写 Go 文件运行 gofmt，不手工改写生成文件

### 完成条件

- 插件作者只通过公开 API 可实现声明、启动、配置更新、Observe/Consume 与命令
- frame 只通过公开 API 可启动和调用插件、提供平台业务实现及配置保存通道
- 公共业务模型只有一份 proto 生成定义
- SDK 没有宿主业务授权清单、授权状态或调用权限检查
- 文档指出的行为都有测试覆盖，剩余限制被明确写出

## 12. 阶段 9：会话租约与插件间能力调用

### 已确认的归属

| 能力 | 公开包 | 公共传输数据 | 内部适配 |
| --- | --- | --- | --- |
| 会话租约 | 根级 `session` | 需要跨进程使用时放 `types/session` | `internal/session`、对应 `internal/rpc` |
| 插件间能力调用 | 根级 `capability` | 请求/结果放 `types/capability` | `internal/capability`、对应 `internal/rpc` |

它们不是 core 提供的平台业务，不放在 `business`。frame 掌握具体租约、提供者索引及路由。插件提供者声明属于 `plugin` 公共接口，Descriptor 上报的是“插件对外提供什么能力”，不是申请宿主业务权限。

### 本轮确认后的实现

- session.Ability.Acquire(ctx,target,ttl)、Renew(ctx,id,ttl)、Release(ctx,id)，直接返回 types/session.Lease，不手写镜像结构
- 联系人 username 是唯一目标，群整体申请，所有群成员共用；正数 TTL 由申请者指定，只显式 Renew 延长，消息消费不自动续期
- 已有有效租约时其他申请直接返回 AlreadyExists；续期、释放只能由绑定连接的持有者执行
- 到期先删除租约，再调用可选 plugin.LeaseExpirationHandler.OnLeaseExpired；不经事件订阅或消费链，不重试，失败记录日志
- 通知与能力处理都进入 runtime.begin，在真实回调退出后才允许排空；通知不持有租约锁，也不保留过期独占资格
- 主动释放、禁用、卸载、配置重载和进程退出清理租约，不发到期通知；进程退出使用 go-plugin 提供的生命周期 context，不轮询 PID 或猜测 gRPC 连接状态
- 租约只影响普通 Consumer，不影响独立 Observer 或命令；Client.Consume 在发 RPC 前检查，frame 路由也可用 Services.SessionHolder 提前选择
- capability.Ability.Call 接收 Name/Payload/Format，返回 Payload/Format；格式必填，请求结果各限 4 MiB
- 插件实现 CapabilityProvider.Capabilities 与 OnCapability；声明随 Describe 上报，与已取消的宿主业务权限无关
- 全局同名能力保留 Priority 数字最小者，同值按 ID 稳定排序，输出冲突警告；胜者未启用或调用失败直接返回错误，不自动改投；移除连接后重建映射
- 不允许经路由自调用；调用 context 继续传播，单次能力转发最长 30 秒，不建立复杂的递归编排或重试系统

frame.NewServices(implementations...) 在主进程启动时构造一次，识别传入对象实际实现的业务接口。所有 frame.Open(ctx,path,services,callbacks) 共享该集合。Callbacks 只包含本插件配置回调，业务实现和进程启动字段不再混在 frame.Options 中，Options 已删除。接收端日志桥接到 frame 已有 slog，不接受 LogOutput。

普通公开调用的预算由传入 context 决定；内部自动配置应用 30 秒、清理和租约通知 10 秒，启动握手 15 秒。主进程通过 frame.AcquireInstanceLock 在启动工作目录下取得 `.run/frame.lock`，插件锁同目录，路径取决于 frame 的工作目录。

遵守单一 frame、单一账号，不引入 tenant/epoch、分布式锁或跨账号路由。

### 各自完成条件

- 插件可以在结构体上声明调用能力，启动注入行为通过 SDK 外部测试
- RPC 类型仅为真实跨进程字段，公共输入/输出不重复手写
- frame 进程中的共享 Services 是唯一索引和租约表，frame 应用不再建立重复事实
- 并发原语来自明确调用关系，并有针对真实竞争的测试

## 13. 阶段 10：frame 仓库接入任务

本节保留 `golem-frame` 仓库的接入职责与验收清单，完成情况以该仓库实际代码和测试为准。SDK 的维护不直接修改 frame 应用文件：

1. frame 主进程先 AcquireInstanceLock，扫描工作目录下 plugins 的二进制；NewServices 装配业务一次，各连接复用该集合，不建立重复租约表或能力索引
2. web/lib core 适配层都先把 core 数据转换到 SDK `types`，之后共用同一分发和插件 API
3. CDN 文件、图片、视频及朋友圈图片、视频上传分别从 `io.Reader` 读取至 EOF、校验声明大小，并把流接入 core 上传流程，不把完整文件聚合为单个 gRPC 消息
4. CDN 图片、视频、视频封面和文件通过服务端流接入 core 下载流程；聊天/记录媒体返回 `message.Media`，朋友圈上传返回独立 URL 结果
5. CDN 上传完成后返回对应媒体、缩略图和视频元数据，插件可构造消息，也可把媒体消息嵌入笔记或聊天记录条目
6. 创建容量为 128 的事件队列；core 消息解析者只负责组装统一事件并发布
7. 分发器读取事件，先安排所有订阅匹配的 Observer，再区分命令与普通消息
8. 每条普通消息的 Consumer 链按 Priority 升序，在一个链内依次等待回调；不同消息链可并发
9. Consumer 仅在 handled=true、err=nil、Next=false 时终止当前链
10. `/` 命令不匹配已注册主命令时回复一次不存在提示，不转成普通消息；Observer 已独立收到消息
11. 所有插件命令建全局索引；主命令冲突告警并保留 Priority 更高（数值更小）的插件整棵命令树
12. 命令 owner/user 检查由 frame 使用可信发送者信息进行，不建立宿主业务能力授权管理
13. frame 在部署目录下管理 `plugins/config.toml`，配置段按插件 ID/确定的稳定键组织
14. 文件变化若可定位插件段，只向该插件发送完整新配置做 CheckConfig；无法定位时对所有插件分别发送完整配置
15. 检查失败记录具体脱敏错误，不调用 ApplyConfig；检查成功后对相同内容应用
16. 命令路径由 SDK 校验，frame 保存该插件配置段；保存完成后安排应用，不在保存 RPC 内等待当前命令退出
17. 文件监听识别 frame 自己刚保存的内容，避免一次 Update 触发第二轮应用
18. 插件重载时先暂停路由；成功启用后才恢复，应用失败时标记该插件不可用
19. 保持 web build-tag 路径不依赖 core 私有代码；仅 lib 构建可依赖 core 二方库

frame 验收在 frame 子仓库完成，包含事件队列、分发链、命令冲突、配置文件检查/应用、web/lib 共用行为测试。SDK 的 proto/RPC contract 需要变更时，回到 SDK 对应阶段更新后再继续。

## 14. 后续 agent 的接手格式

每次接手一个阶段时，在进展说明中写清阶段编号与前置阶段的验证结果。完成时报告：

- 修改文件和对外行为
- 本阶段验收逐项结果
- 实际执行的格式、Buf、test、vet 命令及结果
- 尚未实现的点和依赖的后续阶段
- 是否发现本方案遗漏；如有，先在文档中精准修订再交接

一个 agent 不应在未交付验证结果时跨越多个依赖阶段，也不应因为相邻阶段看起来简单就擅自改 frame、SDK、plugins 多个仓库。
