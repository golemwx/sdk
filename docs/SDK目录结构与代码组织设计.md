# SDK 目录结构与代码组织设计

本文依据 2026-11-15 至 2026-11-16 的需求讨论及 `github.com/golemwx/sdk` 源码编写，并于 2026-12-02 按当前实现复核。它描述重构后的设计，不要求兼容旧项目。核心声明、配置、生命周期、命令、双向通信、会话租约和插件间调用均已实现；frame 应用的目录扫描、消息队列及全局分发由 frame 仓库负责，其接入进度以该仓库为准。具体实施及进度见 [SDK实现方案](SDK实现方案.md)，实际接入见 [SDK使用指南](SDK使用指南.md)。

参考对象是 `D:/Code/Golang/new_golem` 和工作区中的 `back/old-golem-sdk`。参考它们的使用方式和已经遇到的问题，不继承旧项目的目录、类型转换层、状态机或权限机制。

## 1. 已经确定的方向

SDK 要让插件作者专心写业务：声明要用的能力，实现需要的回调，然后调用 `plugin.Serve`。RPC 客户端、服务注册、连接建立和消息封装由 SDK 处理。

本次确认的约束如下：

- SDK 同时封装插件端和 frame 端通信，插件使用 `plugin`，frame 使用 `frame`
- 所有 proto 源文件放在 `proto` 下，用 Buf 生成
- 插件和 frame 都要使用的数据，直接使用 proto 生成的公开类型，不另写一套 Go 数据模型
- RPC 服务定义及纯通信请求、响应放在 `internal/rpc`
- `business` 只放与 core 业务对应的能力接口和常量
- 会话租约、插件间能力调用属于插件框架能力，不放在 `business` 下
- 插件通过导出字段或匿名嵌入声明能力，SDK 自动发现并注入实现，不使用 `unsafe`
- 取消宿主业务能力权限：不收集、不上报、不管理、不检查方法权限
- 保留命令的管理员、普通用户执行范围，它与已经取消的业务能力权限不是同一功能
- 单账号；同一插件身份同一时间只有一个运行进程，frame 同一时间也只有一个实例
- 生命周期使用 `OnLoad/OnUnload`、`OnEnable/OnDisable` 两个成对的可选接口
- 普通消息消费者按优先级升序链式执行，不同消息的链可以同时执行
- 观察者独立投递，不影响消费者链，也不受消费者链终止影响
- 命令由结构体声明，用 Kong 解析；主命令唯一，冲突保留优先级更高的插件
- 插件配置集中保存在部署目录下的 `plugins/config.toml`
- 配置由插件 SDK 解码、比较和校验，由 frame 保存，应用时执行卸载与重新加载
- 不自动回滚配置，不设计多人编辑、版本协商或复杂冲突合并协议
- `Config[T]` 提供公开的 `Snapshot` 副本；只有 `Update` 才能提交修改并持久化

文中的 `/plugins/config.toml` 业务约定按部署目录下的 `plugins/config.toml` 理解，不硬编码为 Windows 盘根或操作系统根目录。文件的绝对路径由 frame 配置并解析。

## 2. SDK、frame 和 core 各自做什么

| 模块 | 负责的事情 | 典型例子 |
| --- | --- | --- |
| core | 平台协议、连接、会话和设备 | 从平台接收协议消息 |
| frame | 业务实现、消息归一化、缓存、插件管理、路由、配置文件 | 把 core 数据转为 SDK 消息，选择该调用哪个插件 |
| SDK 公开包 | 插件和 frame 编程时需要的入口与契约 | `message.Ability`、`plugin.Config[T]`、`frame.Client` |
| SDK 内部实现 | 通信、注入、回调适配、命令解析辅助 | 把 `Send` 调用变成 RPC，再还原为业务调用 |
| 插件 | 具体业务、自己创建的资源和后台任务 | 自动回复、消息统计、定时提醒 |

frame 的 web/lib 两种模式只影响 frame 如何调用 core。插件看到的能力接口保持一致，SDK 不导入 core，也不通过 build tag 依赖 core。

例如发送消息：

```text
插件 p.Message.Send(ctx, msg)
  → SDK 消息 RPC 客户端
  → frame 进程内的 SDK 消息 RPC 服务端
  → frame 提供的 message.Ability 实现
  → frame 自己的 web/lib 统一业务入口
  → core
```

CDN 媒体由独立的 `cdn.Ability` 提供。聊天和记录媒体通过 `UploadFile`、`UploadImage`、`UploadVideo` 流式上传；朋友圈图片和视频使用独立的 `UploadMomentsImage`、`UploadMomentsVideo`，因为 core 使用不同协议且返回 URL 结果。图片、视频封面和文件通过 `DownloadImage`、`DownloadVideo`、`DownloadVideoCover`、`DownloadFile` 服务端流下载。消息业务只负责发送已构造的消息。

插件业务接口与 frame 已接入的 Core 业务域一一对应，包括消息、CDN、联系人、群聊、收藏、标签、小程序、朋友圈、公众号、支付和当前账号。`login`、`sync`、`report` 属于 frame 生命周期或内部链路，不声明为插件能力；`about`、`keeper`、`verify` 等内部服务也不对外声明。

SDK 不在这条链里重复实现平台协议、联系人缓存或插件路由。Message 和 Favorite RPC 不重复校验 Core 已处理的业务参数；SDK 保留消息结构、Favorite CDN 项结构、流协议、配置和框架契约等自身负责的检查，并透传业务参数和下游错误。

## 3. 推荐目录

以下按实际职责列出目录；小文件可以合并，不为凑齐文件名增加转接层。

```text
golem-sdk/
├── README.md
├── go.mod
├── buf.yaml
├── buf.gen.yaml
├── Taskfile.yml
├── topic/                         # 带模块前缀的业务事件主题与层级匹配
│   ├── topic.go                   # Match 与包注释
│   ├── message.go
│   ├── system.go
│   ├── contact.go
│   └── chatroom.go
├── plugin/                        # 插件作者入口
│   ├── interfaces.go              # 基础、生命周期、观察者、消费者等接口
│   ├── serve.go                   # Serve 与启动装配
│   ├── config.go                  # Config[T]、NewConfig、Update、Snapshot
│   ├── config_codec.go            # 未导出的配置编解码、复制、校验辅助
│   ├── runtime.go                 # 未导出的实例运行状态和回调调度
│   ├── lifecycle.go               # 未导出的加载、启用、排空、重载流程
│   └── inject.go                  # 未导出的能力字段和配置句柄发现
├── frame/                         # frame 使用的公开入口
│   ├── client.go                  # 插件进程连接及公开调用方法
│   ├── services.go                # 共享业务装配、全局能力索引与租约入口
│   ├── callbacks.go               # 单插件配置保存与路由通知
│   └── lock.go                    # frame 主进程的部署实例锁入口
├── business/
│   ├── message/
│   │   ├── ability.go             # Send、Revoke 公开接口
│   │   └── types.go               # 业务常量或确有需要的便捷构造
│   ├── cdn/ability.go             # 流式上传和下载媒体
│   ├── contact/ability.go
│   ├── chatroom/ability.go
│   ├── favorite/ability.go
│   ├── label/ability.go
│   ├── miniapp/ability.go       # 小程序登录、数据、手机号、头像与授权
│   ├── moments/ability.go       # 朋友圈查询、发布、互动与管理
│   ├── official/ability.go      # 公众号关注、授权与文章操作
│   ├── payment/ability.go       # 银行卡、收款与红包
│   └── user/ability.go          # 当前账号资料、安全、二维码与运动上报
├── session/                       # 会话租约等插件框架能力
│   └── ability.go
├── capability/                    # 插件间能力调用等插件框架能力
│   └── ability.go
├── types/                         # 公共 proto 生成类型
│   ├── base/
│   ├── message/
│   ├── cdn/
│   ├── contact/
│   ├── chatroom/
│   ├── favorite/
│   ├── label/
│   ├── miniapp/
│   ├── moments/
│   ├── official/
│   ├── payment/
│   ├── user/
│   ├── plugin/                    # 元数据、订阅、插件描述
│   ├── event/                     # 通用 Event oneof
│   ├── system/                    # 机器人系统事件载荷
│   ├── command/                   # 命令树描述、参数描述、调用输入、执行范围
│   ├── session/                   # 联系人租约与到期时间
│   └── capability/                # 全局能力描述、字节载荷及格式
├── internal/
│   ├── rpc/                       # 生成的 gRPC 服务与通信请求、响应
│   │   ├── plugin/
│   │   ├── frame/                 # 配置保存等插件到 frame 的通信
│   │   ├── message/
│   │   ├── cdn/
│   │   ├── contact/
│   │   ├── chatroom/
│   │   ├── favorite/
│   │   └── label/
│   ├── transport/                 # go-plugin 配对、握手、broker、连接释放
│   ├── plugin/                    # 插件回调的 RPC 服务适配
│   │   └── server.go              # handler 接口、控制及业务 RPC 适配
│   ├── frame/                     # 实例专属配置保存服务适配
│   ├── business/                  # 各业务的 RPC 客户端和服务端
│   │   ├── registry.go            # 业务接口、插件客户端与 frame 服务的共享注册表
│   │   ├── message/
│   │   │   ├── client.go
│   │   │   └── server.go
│   │   ├── cdn/
│   │   │   ├── client.go
│   │   │   └── server.go
│   │   ├── contact/
│   │   ├── chatroom/
│   │   ├── favorite/
│   │   └── label/
│   ├── session/                   # 会话租约的 RPC 适配
│   ├── capability/                # 插件间调用的 RPC 适配
│   ├── framework/                 # frame 进程内唯一的能力索引与租约状态
│   ├── command/                   # 内部分词、Kong 适配、命令描述提取、参数解析
│   ├── validate/                  # 共用字段校验与中文错误整理
│   ├── logging/                   # slog 与 go-plugin 日志适配
│   ├── fault/                     # 内部上下文检查、回调 panic 保护
│   └── patch/                     # proto 生成工具需要的扩展
├── proto/
│   ├── types/                     # 与 types 对应的源定义
│   └── internal/
│       ├── rpc/                   # 与 internal/rpc 对应的源定义
│       └── patch/
├── scripts/
└── docs/
    ├── SDK目录结构与代码组织设计.md
    ├── SDK实现方案.md
    └── SDK使用指南.md
```

测试跟随被测包放置，不建立一个把所有测试集中起来的顶层包。示例也应随功能完成逐步补充。

`frame/testdata/plugin/main.go` 是只依赖公开 API 的可编译插件夹具，测试将它复制到独立临时模块并构建多个插件进程，验证整群租约与跨插件调用。没有用户可用的公共 `command` 包，分词是内部实现。

### 3.1 为什么允许 plugin 包里有 runtime.go

“公开包”不等于“包里的所有实现都对插件公开”。Go 中只有导出的标识符构成调用入口。一个小写的 `runtime` 类型及其辅助函数，不需要插件作者知道，也不会成为必须维护的公开 API。

这里让插件生命周期与配置调度留在 `plugin` 包，目的是让它们直接使用公开接口和 `Config[T]` 的私有方法。真正的 RPC 包装与连接仍然在 `internal`。

如果 `plugin.Serve` 导入 `internal/plugin`，又让 `internal/plugin` 导入 `plugin.Config` 和 `plugin.Lifecycle`，就会形成循环依赖。为解决这个问题再增加一套公共接口别名、注册容器或多个转接包，不符合本项目的简单性要求。

因此，本设计选择：公开接口由 `plugin` 真正定义，未导出的运行时也在这个包；内部 RPC 适配器只接收一个最小处理接口，不反向导入 `plugin`。

### 3.2 为什么需要 frame 公开包

frame 是独立模块，不能导入 `github.com/golemwx/sdk/internal/rpc`。它必须通过 SDK 提供的公开入口操作通信。

`frame.Client` 面向一个插件进程，提供描述查询、初始化、生命周期、配置检查与应用、事件和命令调用等方法。它不扫描插件目录，不决定优先级，不管理所有插件，也不监听配置文件。

启动入口为 `frame.Open(ctx, path, services, callbacks)`。path 由 frame 扫描工作目录下的 `plugins` 得到；不传业务启动参数、不额外配置环境变量，插件子进程工作目录固定为 frame 当前工作目录。`frame.NewServices(implementations...)` 在 frame 启动时装配一次，所有连接共享，新增平台业务不用继续扩大 Options。配置的 SaveConfig、BeforeApply、AfterApply 放在单插件 `Callbacks` 中。`frame.Options` 已删除。

共享 Services 在 frame 进程中持有唯一的能力索引和租约事实，frame 应用直接使用这个服务，不再实现另一份同类索引。Client 对订阅和有效租约在 RPC 前做筛选；队列、完整消费链、命令冲突及文件监听仍由 frame 应用实现。

frame 自己的插件管理器负责这些策略，再调用 `frame.Client`。进程的低层启动、连接和关闭可以由 SDK 封装，但何时启动哪个插件仍由 frame 决定。

## 4. 包依赖必须单向

依赖的核心关系如下，箭头表示左边导入右边：

```text
business/*              → types/*、标准库
session、capability     → types/*、标准库
plugin                  → business/*、types/*、internal/business、internal/plugin
plugin                  → internal/command、internal/validate
plugin、frame           → session、capability、internal/session、internal/capability
frame                   → business/*、session、capability、types/*、internal/business、internal/frame
plugin、frame           → internal/transport
internal/plugin         → types/*、internal/rpc/*、gRPC status
internal/frame          → business/*、session、capability、types/*、internal/rpc/*
internal/business       → business/*、types/*、internal/business/*、internal/rpc/*
internal/business/*     → business/*、types/*、internal/rpc/*
internal/session        → session、types/session、internal/rpc/*
internal/capability     → capability、types/capability、internal/rpc/*
internal/command        → types/command、command、Kong
internal/rpc/*          → types/*、gRPC/protobuf
```

必须遵守的规则：

1. `internal/plugin` 不导入公开 `plugin`；`internal/frame` 不导入公开 `frame`
2. `business` 只放与 core 业务对应的能力声明、常量和简单公共操作，不导入 RPC 实现
3. 会话租约和插件间调用放在 `session`、`capability`，不伪装成 core 的平台业务
4. `types` 不导入 `business`、`plugin`、`frame` 或 RPC 包
5. 模块根目录不承载公开业务 API；主题由 `topic` 提供，不为迁移保留根包常量别名
6. `internal/transport` 不依赖插件业务类型，服务注册通过调用方提供的函数完成

`types` 的生成代码可能引用 `internal/patch` 中的描述符扩展，这是生成工具的依赖，不是运行时业务耦合。不要为了隐藏这项工具依赖，复制一套公共数据模型。

### 4.1 内部处理接口如何避免循环依赖

`internal/plugin` 在自己的包中声明 RPC 服务端需要的处理接口，例如检查配置、应用配置、观察事件、消费事件。参数使用标准库和公共 `types` 类型，不使用公开 `plugin` 包里的类型。

公开 `plugin` 包中的私有 `runtime` 实现这些方法，`Serve` 将实例传入适配器即可。适配器只负责协议处理，再把调用交给运行时。

不把这套内部处理接口重新导出成 `plugin.Runtime`，也不要求插件作者实现它。插件作者只实现 `Lifecycle`、`Observer` 等真正的插件接口。

同理，`Config[T]` 的 `bind`、`decode`、`apply` 等方法可以保持小写，因为使用它们的运行时就在同一个 `plugin` 包中。不再向插件暴露 `BindClient`、`Load`、`DefaultTOML` 这类管理方法。

## 5. proto 与公共类型怎样划分

判断类型放在哪里，先看“谁需要在业务代码里使用它”，不要只看它是否出现在 RPC 中。

| 类型 | 生成位置 | 原因 |
| --- | --- | --- |
| 联系人、群、消息、发送回执 | `types/contact`、`types/chatroom`、`types/message` | 插件直接读取和构造 |
| 插件元数据、订阅 | `types/plugin` | 插件直接声明 |
| 通用 Event | `types/event` | 插件和 frame 共用消息、系统、联系人及群事件契约 |
| 机器人生命周期载荷 | `types/system` | 系统事实使用独立载荷，聊天系统提示仍属于 Message |
| 插件完整描述 Descriptor | `types/plugin` | frame 的公开 API 需要返回它 |
| 命令树、参数描述、执行范围、调用输入 | `types/command` | frame 路由、帮助与插件处理需要使用 |
| 插件间能力调用请求和结果 | `types/capability` | 提供者、调用者和 frame 都需要使用；属于框架契约 |
| 会话租约数据 | `types/session` | 插件和 frame 都需要使用；属于框架契约 |
| SendRequest、SendResponse、broker ID | `internal/rpc/*` | 只用于运输和连接 |
| gRPC 服务、客户端、注册函数 | `internal/rpc/*` | 不属于插件编程入口 |
| 调用错误分类 | `google.golang.org/grpc/codes`、`status` | 使用标准状态，不另定义 Category 和错误 proto |

例如 `SendRequest` 内部直接引用 `types/message.Message`，`SendResponse` 内部直接引用 `types/message.Receipt`。包装层只取出或装入字段，不逐字段复制消息模型。

同样，`DescribeResponse` 引用公开 `types/plugin.Descriptor`。frame 需要读取描述，不意味着 frame 应看到 RPC 响应壳或 gRPC 客户端。

不要使用以下形式重新定义生成类型：

```go
type Metadata plugintype.Metadata
```

这是一个新类型，既不是别名，也不会继承原类型的方法。本设计统一直接使用 `types` 中的原类型，减少重复入口。接口声明、泛型配置句柄和运行资源不是传输数据，可以正常手写 Go 类型。

proto message 按指针传递，列表使用指针列表，避免把包含 protobuf 内部状态的生成结构体按值复制。修改 proto 后通过 Buf 重新生成，不手工编辑 `.pb.go`。

`buf.gen.yaml` 使用本地 protopatch wrapper，proto 显式声明 `go_package`，Go 与 gRPC 生成统一处理嵌套消息命名。旧错误类型及其根包生成例外已删除。新加 proto 时检查实际生成路径与依赖方向，不再增加第二套生成流水线。

## 6. 业务能力声明和注入

### 6.1 插件作者的使用方式

以下是目标 API 片段，不是当前已经能够运行的示例：

```go
// ExamplePlugin 展示命名字段与匿名嵌入
type ExamplePlugin struct {
    *plugin.Config[Settings] // 插件配置
    Message message.Ability // 通过实例.Message.Send 调用
    contact.Ability         // 通过实例.Get 等提升的方法调用
}
```

如果只匿名嵌入 `message.Ability`，就可以写 `实例.Send(ctx, msg)`。多个能力匿名嵌入时若方法同名，应改用命名字段解决歧义，不让 SDK 自动猜测想调用哪个方法。

`message.Ability` 的业务方法继续使用 `context.Context`、`types/message.Message` 和 `types/message.Receipt`，不能出现 `ServiceClient`、`SendRequest` 等 RPC 类型。

### 6.2 发现和注入规则

为了让规则容易理解和排查，第一版采用明确范围：

1. `Serve` 接收非空结构体指针
2. 扫描插件结构体直接声明的字段，识别 SDK 已知的能力接口类型
3. 支持导出的命名字段和匿名嵌入的能力接口；不写未导出字段，不使用 `unsafe`
4. 按准确的能力类型匹配，不因为一个任意接口“刚好有同名方法”就注入
5. 同一能力声明多次时，每个匹配字段都指向该插件实例绑定的同一个能力客户端
6. 第一版不递归扫描任意对象图、业务字段或任意嵌套容器；需要组合时把能力明确声明在插件结构体上
7. 配置句柄最多一个，必须完成构造；可以匿名嵌入，也可以声明为导出命名字段

上述扫描范围属于首版实现约定。能力只扫描插件结构体的直接字段；配置句柄也只扫描直接字段，不递归任意对象图或嵌套容器。

启动时先发现字段并记录注入位置，`Describe` 不需要调用宿主业务。宿主反向连接建立后完成注入，再调用 `OnLoad`。`Metadata`、订阅声明、命令声明阶段不应使用尚未连接的能力。

能力字段在初始化后保持稳定，不在每次事件、每次启用时重新赋值。配置重载也复用已经建立的连接和能力对象。

### 6.3 不再保留宿主业务能力权限体系

插件声明宿主业务能力字段只是注入依据，不生成权限清单，也不进入 `Describe`。移除旧的宿主能力授权声明和流程。若元数据中的字段表示插件“需要宿主批准后才能调用哪些能力”，也从新契约删除。

插件提供给其他插件调用的能力仍需要上报，以便 frame 建立调用路由。这是能力提供者声明，不是宿主业务权限申请，使用独立的提供能力描述。

`business/*` 中的全局 `Instance` 也不再作为插件入口。连接和客户端属于当前插件实例，通过能力字段使用即可。

通信边界仍需要校验请求格式、连接归属和配置所有者。例如插件保存配置时，frame 从已绑定连接识别插件，只修改该插件自己的配置段；不接受请求携带的任意插件 ID 或文件路径作为保存依据。这些是边界校验，不是业务能力权限系统。

## 7. 插件接口与生命周期

### 7.1 基础接口和两个生命周期接口

以下接口展示目标形态。接口由公开 `plugin` 包直接声明：

```go
// Plugin 提供固定的插件元数据
type Plugin interface {
    Metadata() *plugintype.Metadata
}

// Lifecycle 管理插件资源的加载与卸载
type Lifecycle interface {
    OnLoad(ctx context.Context) error
    OnUnload(ctx context.Context) error
}

// EnableLifecycle 管理插件的启用与禁用
type EnableLifecycle interface {
    OnEnable(ctx context.Context) error
    OnDisable(ctx context.Context) error
}
```

两个生命周期接口都可选，不强制插件声明没有用到的生命周期。实现了一对中的一个方法却漏掉另一个，启动时给出明确错误，避免整对接口被静默忽略。

采用成对接口的目的，是把“创建资源与释放资源”“开始工作与停止工作”放在一起。这里不再使用 `OnStart/OnStop`，避免与插件进程的启动、退出混淆，也不为旧名称保留兼容适配。

### 7.2 生命周期各自负责什么

| 阶段 | 调用 | 插件应做的事情 |
| --- | --- | --- |
| 加载 | `OnLoad` | 使用当前 Snapshot 创建资源，如数据库、业务客户端 |
| 启用 | `OnEnable` | 启动定时任务等持续工作，准备接受业务调用 |
| 禁用 | `OnDisable` | 停止并等待启用期任务结束，暂不销毁加载期资源 |
| 卸载 | `OnUnload` | 释放加载期资源，允许后续重新 OnLoad |

资源准备失败时，`OnLoad` 自行关闭本次已经创建的部分资源，不把半成品留给下一次调用。`OnEnable` 失败时同样清理本次启动的任务。

`OnUnload` 成功后实例可以重新 `OnLoad`。永久退出是另外的连接、进程关闭动作，不能继续使用当前代码中“Unload 后实例永久不可用”的含义。

### 7.3 正常流程

```text
进程启动
  → 检查插件声明，读取固定元数据与默认配置模板
  → Describe
  → Initialize：建立 frame 反向调用通道并注入能力字段
  → CheckConfig：检查 frame 保存的初始配置
  → ApplyConfig：首次安装正式配置和 Snapshot，不运行生命周期
  → Load
  → OnLoad
  → Enable
  → OnEnable（frame 希望该插件处于启用状态时）
  → 开放业务调用

暂时禁用：停止新投递 → 排空当前调用 → OnDisable
再次启用：OnEnable → 开放业务调用
彻底卸载：禁用流程（若已启用）→ OnUnload → 关闭连接与进程
```

`Initialize` 只执行一次，负责绑定反向调用服务和注入能力字段，不携带配置、不调用生命周期。初始配置通过 `CheckConfig` 检查，通过后 `ApplyConfig` 安装；此时插件尚未加载，所以只设置正式配置和 Snapshot，不调用卸载、加载或启用回调。检查失败时保留控制连接供管理员修复配置，不进入 `OnLoad`，也不投递业务。frame 区分“进程已连接”“已初始化”“配置已安装”和“插件已可用”。

上述配置步骤只适用于 Descriptor 声明存在配置句柄的插件。没有配置的插件在 Initialize 后直接 Load，再按期望状态 Enable；向未声明配置的插件下发配置应返回明确错误。

### 7.4 启用期上下文与排空

`OnEnable` 中启动的后台任务需要一个由 SDK 持有取消函数的启用期 context。每次启用创建新 context，禁用时取消。不能仅使用 `context.WithoutCancel` 生成一个再也无法取消的上下文。

普通 RPC 的超时用于限制一次调用；启用期 context 用于管理长期任务，不能因为 `Enable` RPC 返回就被释放。`OnEnable` 本身应快速完成任务启动并返回，不在里面永久阻塞。

禁用或重载时采用以下顺序：

1. frame 暂停对该插件的新路由，插件 SDK 同时关闭本地业务调用入口
2. 取消启用期 context，通知后台任务停止；对仍在执行的调用按排空策略等待或发出取消
3. 等待已进入的观察、消费、命令、插件能力处理函数真正返回
4. 调用 `OnDisable`，由插件等待自己启动的后台任务退出
5. 只有前述步骤完成后，才允许 `OnUnload` 和 Snapshot 替换

`OnDisable/OnUnload` 获得独立且有界的清理 context，不复用已经取消的启用期 context。

context 取消和 RPC 超时都不等于 Go 处理函数已经停止。SDK 的在途计数必须跟随实际处理函数退出，不能在网络调用方超时时直接归零。无法排空时报告失败，不能继续释放仍被使用的资源。

业务函数之间正常并发，不用生命周期大锁包住所有业务回调。状态检查和在途计数只占用短临界区；调用插件代码、等待后台任务、执行 RPC 时不持有这把状态锁。

## 8. 观察者、消费者与消息链

### 8.1 公开接口

```go
// Subscriber 声明插件关心的主题与订阅模式
type Subscriber interface {
    Subscriptions() []*plugintype.Subscription
}

// Observer 接收独立观察投递
type Observer interface {
    OnObserve(ctx context.Context, event *eventtype.Event)
}

// Consumer 参与普通事件消费者链
type Consumer interface {
    OnConsume(ctx context.Context, event *eventtype.Event) bool
}
```

订阅模式使用现有 proto 枚举即可。声明观察模式必须实现 `Observer`，声明消费模式必须实现 `Consumer`，不匹配在启动时报告错误。

允许同一主题同时声明两种模式。同一个插件会分别收到一次观察调用和一次消费调用，不把它们合并成一次调用。相同主题、相同模式的重复声明应规范化去重，避免重复投递。

`topic.Match` 按相等或订阅加 `::` 前缀覆盖子主题，多条重叠订阅命中时每种模式也只投递一次。topic 仅组织带模块前缀的常量与匹配，不放载荷结构。消息、系统、联系人、群事件统一支持两种模式，不增加类别限制或主题载荷校验。

Event 只保留 ID、Topic、Timestamp 和 Data oneof。联系人与群事件载荷分别在 `types/contact`、`types/chatroom` 中复用现有 Contact、Member、Announcement，资料变化使用 Before/After 与 FieldMask。依赖由 Event 指向业务类型，业务类型不反向依赖 Event。载荷与业务确认规则见 [事件主题与载荷设计方案](../topic/事件主题与载荷设计方案.md)。

### 8.2 frame 的分发流程

```text
core 同步输入与 frame 生命周期变化
  → frame 归一化、确认业务事实并更新缓存，组装 SDK 事件
  → 容量暂定为 128 的事件队列
  → 分发器读取事件
      ├─ 为匹配的观察者安排独立调用
      └─ 仅对入站文本判断是否为以 / 开头的命令
          ├─ 是：路由到唯一命令处理者，或者回复命令不存在
          └─ 否：为该事件创建一个消费者链 goroutine
                    → 按 Priority 升序调用匹配的消费者
```

消息统计观察者能够看到普通消息、命令消息和不存在的命令消息。观察分支在命令分流之前确定，不因为消息以 `/` 开头而遗漏。

同一条消费者链内部逐个等待插件返回；不同事件各有自己的链，因此同一插件可能同时处理多条消息。观察者调用独立安排，不能在执行消费者链之前同步等待所有观察者完成。

`Priority` 与 `Next` 放在插件公开元数据中，frame 据此路由。优先级数值越小越先执行，同值按插件 ID 稳定排序。`Next` 只控制消费者链，不控制观察者或唯一命令路由。

| OnConsume 返回 | Next | 链的行为 |
| --- | --- | --- |
| `false` | 任意 | 继续 |
| `true` | `true` | 继续 |
| `true` | `false` | 终止当前消费者链 |

观察者和消费者自行处理或记录业务错误；消费回调返回 `false` 时，frame 继续链。消费者超时、进程故障或普通回调 panic 转换为调用错误后，frame 可以继续链；但 SDK 仍需正确跟踪实际尚未退出的工作。

### 8.3 队列与并发的边界

128 是等待事件的队列容量，不是在执行的 goroutine 数量上限。按当前已确认的模型，每条消费者链一个 goroutine；本设计不额外添加每插件队列、worker pool、全局串行器或持久化消息系统。

队列满时如何背压、运行中的链数量是否需要限制，是 frame 实现时结合实际流量确定的策略，不属于 SDK 的公开契约。不能在文档或界面中声称“容量 128 保证系统最多并发 128 条”。

事件输入作为只读数据使用。SDK 不鼓励回调修改传入消息来影响链中后续插件。跨进程 RPC 本身会解码出各自的数据，不另外为每个字段创建一套手写模型。

## 9. 结构体命令与 Kong

### 9.1 采用 Kong，但不暴露解析器对象

插件通过 `Commands() any` 返回结构体命令声明，命令节点用结构体和 tag 声明，处理方法使用 `Run`。SDK 用 Kong 生成描述、完成参数绑定与调用。

Kong 是内部实现依赖。插件可以使用约定的 tag 和 `Run` 签名，但不需要拿到 `*kong.Kong` 或 `*kong.Context`。不要为了隐藏 tag 再设计一套同义标签和转换语言。

声明片段如下，辅助调用参数由 SDK 绑定：

```go
// Commands 定义插件的主命令
type Commands struct {
    Echo EchoCommand `cmd:"" name:"echo" help:"回显文本"` // 回显命令
}

// EchoCommand 定义回显命令的参数
type EchoCommand struct {
    Text string `arg:"" required:"" help:"需要回显的文本"` // 文本
}

// Run 执行本次回显命令
func (command *EchoCommand) Run(ctx context.Context, instance *ExamplePlugin) error {
    return instance.reply(ctx, command.Text)
}
```

示例中的 `reply` 是插件自己的业务方法，不是隐含存在的 SDK API。真正需要共用回复入口时再在 `command` 包声明小接口，不强制引入一个包含所有宿主能力的巨型命令上下文。

### 9.2 分工

| 环节 | 负责方 |
| --- | --- |
| 读取结构体声明、检查标签、生成命令树 | SDK `internal/command` |
| 保存主命令索引，处理冲突，选择插件 | frame |
| 识别管理员身份，检查命令执行范围 | frame |
| 文本分词、Kong 参数解析、生成帮助、调用 Run | SDK |
| 命令业务行为 | 插件 |

frame 只为路由读取主命令，并使用 SDK 上报的描述检查执行范围；参数语义不在 frame 里再实现一遍。分词的引号、转义规则由 SDK 明确定义，不能简单 `strings.Fields` 后声称支持带空格的字符串参数。

每次调用创建独立的命令值和解析上下文。共享的只有不变的声明类型和命令描述，不共享可被解析器写入的字段。不为避免参数竞争而串行执行整个插件的所有命令。

帮助和解析错误作为调用结果处理，由 frame 或约定的回复入口输出消息。Kong 不读取插件进程的 `os.Args` 执行业务命令，不调用 `os.Exit`，不把帮助直接打印到 go-plugin 使用的通信输出。

Trace 选中一个仍包含子命令的节点、但输入没有选择子命令时，SDK 返回该节点的帮助文本；显式 `--help`/`-h` 仍显示当前选中节点的帮助。父节点的 owner 范围检查先于帮助生成。叶子命令缺参、多参、未知命令或参数时，SDK 返回具体原因和当前命令帮助，不进入命令 `Run`；`Run` 本身返回的业务错误仍作为 error 传播。

### 9.3 主命令唯一与执行范围

主命令冲突时，frame 输出包含冲突命令及候选插件 ID 的警告，保留 Priority 更小的插件。整棵主命令树归胜出插件所有，不把另一个插件的子命令拼进去。

同值按插件 ID 稳定排序。别名也必须参与唯一性检查，不能通过别名绕过冲突处理；主命令树被淘汰时，其别名不继续暴露同一棵被淘汰的树。

未找到主命令时，frame 回复一次“命令不存在”，结束命令分支，不退回普通消息消费者链。观察者已经获得独立投递，不受影响。已找到主命令但参数不正确时，返回该命令的参数错误或帮助，不换一个插件尝试。

命令的 `owner/user` 执行范围继续保留，使用公开 `types/command` 中的枚举描述。frame 根据真实发送者判定管理员身份，默认普通用户范围，父命令的管理员限制不能被子命令放宽。

这项范围控制用于决定谁可以执行命令，不恢复 `message::send` 等宿主业务能力授权体系。

## 10. 配置：一份正式值，一份插件工作副本

### 10.1 Config[T] 的公开使用方式

插件可以匿名嵌入 `*plugin.Config[Settings]`，也可以把它声明为导出命名字段。两种方式使用同一个配置句柄和同一套生命周期规则：匿名嵌入可直接访问 `Snapshot`、`Update`，命名字段通过 `p.Config.Snapshot`、`p.Config.Update` 访问。

```go
// 使用匿名嵌入时，业务代码可以直接访问 Snapshot 和 Update
type EmbeddedPlugin struct {
    *plugin.Config[Settings] // 配置句柄
}

// 使用命名字段时，访问通过 Config 字段
type NamedPlugin struct {
    Config *plugin.Config[Settings] // 配置句柄
}

// Settings 定义插件配置
type Settings struct {
    Prefix string `toml:"prefix"`                   // 回复前缀
    APIKey string `toml:"api_key" validate:"required"` // API 密钥
}
```

这里的 `Settings` 是插件自定义的本地配置结构，当然需要手写 Go。它通过 TOML 传输，不属于 SDK 要重复定义的公共 proto 业务模型。

`NewConfig[T](defaults T)` 返回 `(*Config[T], error)`。构造错误用于报告配置结构不受支持、不能编码等问题，不吞掉错误再返回 nil。构造时允许默认模板尚未满足业务必填条件，例如默认 API Key 为空。

运行时通过直接字段的准确配置句柄类型发现匿名嵌入或导出命名字段。两者都必须是 `*plugin.Config[T]`，并使用 `NewConfig` 正常构造。配置字段不导出、存在多个句柄、句柄为 nil 或配置类型不支持时，在 `Serve` 的启动检查阶段返回带字段名的错误。能力发现和配置句柄发现使用各自的规则，不把 Config 当作宿主业务能力。

配置的内部逻辑可理解为下表。字段名是设计说明，不要求逐字照搬：

| 数据 | 含义 | 何时变化 |
| --- | --- | --- |
| 私有 `config` | 当前正式生效的配置，插件不能直接修改 | 初始化、配置正式应用 |
| 公开 `Snapshot` | 与 config 完全分离的插件工作副本 | 每个加载周期开始前由 SDK 重建 |
| 私有默认模板 | 用于首次生成配置和补齐缺失字段 | 构造后固定，可保存为 TOML 模板 |
| 临时候选配置 | 正在检查或等待应用的新值 | 配置修改期间存在，结束后释放 |

不把“已保存但尚未应用”的候选值提前写入正式 `config`，否则 Snapshot 仍是旧值，而 SDK 又会宣称新值已经生效。

### 10.2 Snapshot 的使用约定

`Snapshot` 是字段，不是每调用一次就复制的函数。插件处理事件时直接读取 `实例.Snapshot.Prefix`，不产生整份配置的逐事件复制。

初始化和应用新配置时，SDK 分别建立独立的 `config` 与 `Snapshot`。两者不能共享 map、slice 底层数组或可变指针对象，传给构造函数的默认值也不能与它们共享这些数据。

插件可以修改 Snapshot，但必须知道：

1. 修改只影响该工作副本，不校验、不持久化、不改变 SDK 的正式配置
2. 修改 map、slice 和普通字段的并发安全由插件负责，SDK 无法拦截直接字段访问
3. 后续配置重载会重建 Snapshot，临时修改不会自动保留
4. `Update` 的候选值从 SDK 管理的配置生成，不从 Snapshot 生成
5. 若想持久化某个值，必须在 Update 回调中明确赋值
6. 不要把 Snapshot 长期缓存到包级变量或跨加载周期保存其内部指针

业务计数器、正在进行的会话等运行状态应放在插件的独立字段里，不建议混入 Snapshot。

深复制仅发生在低频的构造、配置候选处理、加载周期切换。配置类型限定为可支持的 TOML 纯数据结构，不在配置里放连接、锁、channel、函数或任意循环对象图。复制与相等比较应针对这组支持的类型实现和测试，不借机写通用对象复制框架。

配置中的 nil 集合、空集合等差异，若 TOML 本身不能表达，就按约定的配置语义比较；不能拿两个不同的原始文本直接判断业务配置不同。

当前实现对解码后的类型值编码为规范 TOML，再比较规范值。显式 map/slice 整体替换默认集合，空表能清空默认 map；未提供的字段继承默认值。Update 若把字段改为 TOML 无法持久化的省略值，导致重读后恢复默认值，就在保存前拒绝，并提示显式设置可表达的值。

### 10.3 校验分三步，外部资源检查留给 OnLoad

实际候选配置的检查顺序：

1. 从独立的默认模板开始，覆盖当前收到的完整配置段；拒绝未知字段和字段类型错误
2. 执行 `validate` 标签检查，例如必填、长度、取值范围
3. 如配置类型实现 `Validate() error`，在候选值上执行跨字段等自定义检查

自定义 `Validate` 不能修改正式配置、Snapshot、文件或外部资源，也不依赖正在运行的插件实例。它只回答“这份候选值是否合法”。校验方法不能通过日志暴露密钥等字段原值。

网络是否连通、数据库是否能打开属于 `OnLoad` 的资源准备。校验通过不承诺这些操作一定成功。

允许默认模板缺少必填值。`Describe` 仍可以上报该模板，让 frame 保存并由管理员补齐。只有实际进入 `OnLoad` 前才要求完整业务校验通过。

比较是否变化时，还要区分“已有合法生效配置”与“只有未完成的默认模板”：前者相同可跳过校验和重载；后者即使文本与默认模板相同，也必须执行首次加载校验，不能因此放过空 API Key。

## 11. 配置入口一：管理员修改 plugins/config.toml

### 11.1 frame 按插件段定位变化

所有插件的配置在同一个文件中。定位变化指确定哪个插件的配置段发生变化，不是向插件发送字段级补丁。

```text
旧文件：插件 A 配置、插件 B 配置、插件 C 配置
新文件：插件 A 配置、插件 B 新配置、插件 C 配置

能够可靠确定 B 变化：只向 B 发送 B 的完整新配置
无法可靠确定变化对象：分别向 A、B、C 发送各自的完整配置
```

文件监听通常只告诉 frame 文件发生了变化，不直接提供插件 ID。frame 可以通过解析后的前后内容定位变化；如果保存旧内容、判断差异的成本不值得，第一版直接检查各插件也符合要求。

比较依据不能只用文件更新时间。只修改 TOML 注释或排版，不应导致插件重载。

frame 解析整份文件失败时记录错误，不下发任何候选配置。配置文件中暂时没有对应运行进程的部分保留在文件中，不能因无法发送检查而静默删除。

### 11.2 检查与应用是两次不同的操作

检查阶段：

```text
frame → CheckConfig(某插件的完整配置)
      → 插件 SDK 解码并补齐默认值
      → 与正式生效配置比较
      → 相同：返回未变化
      → 不同：执行字段和自定义校验
      → 返回校验结果
```

`CheckConfig` 不更新 config 或 Snapshot，不执行生命周期，不写文件。

应用阶段：

```text
frame 收到校验通过
  → 暂停该插件路由
  → ApplyConfig(刚才通过检查的同一份完整配置)
  → SDK 关闭业务入口、排空、禁用、卸载、替换、加载、恢复启用
  → frame 根据结果恢复路由或记录不可用状态
```

frame 保留已检查的那份输入用于正式应用，不检查完后随手重读文件并替换成另一份内容。这里不需要 revision、事务 ID 或编辑会话协议。

正式应用入口仍复用相同的解码和校验函数，避免不经检查直接调用应用入口就应用非法配置。再次检查是低频配置路径上的边界校验，不再维护第二套校验规则。

不变化的配置正常跳过。但如果上一次 `OnLoad` 已失败，管理员明确要求重试应用时，不能仅凭配置值相同就宣布插件恢复；需要重新执行失败的加载流程。

不同插件独立得到结果：B 校验失败只影响 B，不能阻止 A 应用其合法配置。日志指出插件及字段错误，不输出整份配置内容。

## 12. 配置入口二：管理员通过命令修改

### 12.1 Update 的含义

典型业务操作如下：

```go
// ChangePrefix 提交新的回复前缀
func (instance *ExamplePlugin) ChangePrefix(ctx context.Context, prefix string) error {
    return instance.Update(ctx, func(candidate *Settings) error {
        candidate.Prefix = prefix
        return nil
    })
}
```

SDK 内部执行：

```text
检查并占用该插件的配置更新状态
  → 复制正式配置生成候选值
  → 调用修改回调
  → 标签校验与自定义校验
  → 编码为 TOML
  → 请求 frame 保存到本插件配置段
  → 保存成功，受理配置应用
  → Update 返回
  → 当前业务回调结束后，再完成配置应用
```

修改回调不得保存 candidate 指针供之后继续写入，也不得递归调用 Update。SDK 应在接收修改结果时取得自己的独立数据，避免回调保留的对象影响后续生效配置。

frame 保存插件配置段时保留其他插件的配置，不能把单插件 TOML 覆盖写成整个 `plugins/config.toml`。保存失败就返回错误，不启动重载。

`Update` 返回 nil 表示“保存完成、应用已受理”，不表示新资源已经加载成功。命令回复宜使用“配置已保存，正在应用”，应用失败由 frame 记录并展示真实状态。

### 12.2 不要在保存 RPC 里同步等待重载结束

实际存在的调用链是：

```text
frame 等待命令结束
  → 命令调用 Update
  → Update 等待 frame 保存
```

如果 frame 的保存处理函数再同步等待 `ApplyConfig`，而应用又等待命令排空，就会互相等待。

因此统一由 frame 的控制流程在保存成功后安排应用任务，保存响应不等待完整重载。SDK 的 Update 返回后，本次命令能够结束，应用流程才继续。

这仍然是“SDK 控制配置替换”：frame 只负责安排应用和路由状态，真正的禁用、卸载、替换、加载、启用顺序由插件 SDK 运行时执行。插件代码不需要自己调用生命周期。

Snapshot 在当前命令执行期间保持旧副本，直到旧调用结束并进入加载周期切换。

### 12.3 只处理真实的重复通知与在途修改

frame 写文件之后，会收到文件监听通知。这是正常保存流程必然发生的情况，不是多个管理员并发编辑。

frame 可将自己刚保存的插件配置段更新为已知内容，用同一段内容比较过滤重复通知；即使重复检查到达 SDK，与已受理候选值相同也不应再次排队重载。只记当前生效值和至多一个待应用值即可。

从复制正式配置之前，就在短临界区内检查并占用该插件的更新状态，覆盖修改回调、校验、保存和应用全过程。离开短临界区后再执行回调或 RPC，不跨这些操作持有状态锁。修改回调、校验或保存失败时释放占位；成功受理后由应用完成或明确失败的收尾流程释放。这样两个消息回调不能在第一次保存尚未完成时，都从同一份旧值构造更新。

该状态尚未释放又收到同一插件的 Update，第一版明确返回“配置正在更新，请稍后重试”。不要从旧配置默默构造第二个候选值覆盖第一次修改，也不要设计候选版本链和合并器。

这是对插件多消息回调可能调用 Update 的基本保护，不假定管理员会同时修改文件和发送命令。对于同时编辑两个入口的极少见情形，本次不设计冲突合并保证；日志说明操作结果，由管理员完成当前应用后再修改。

生命周期回调内部不发起 Update：它会递归要求当前正在执行的生命周期重载。SDK 应给出明确错误，而不是等待自己完成。

## 13. 正式应用配置的顺序与失败行为

### 13.1 已启用插件

```text
候选配置检查通过、按入口要求完成保存
  → frame 暂停新路由，SDK 关闭本地业务入口
  → 取消启用期后台任务，等待当前业务调用结束
  → OnDisable，并确认后台任务结束
  → OnUnload，仍然读取旧 Snapshot
  → 替换私有 config，创建独立的新 Snapshot
  → OnLoad，读取新 Snapshot
  → OnEnable，创建新的启用周期
  → SDK 开放入口，frame 恢复路由
```

### 13.2 已禁用插件

```text
检查通过 → OnUnload → 替换配置和 Snapshot → OnLoad
```

保持禁用，不调用 OnEnable。尚未成功加载的插件没有旧资源需要卸载，候选配置合法后直接走加载；是否启用继续服从 frame 保存的期望状态。

控制连接、能力客户端、固定元数据和命令声明不会因为一次配置重载重新创建。插件的业务资源由 OnUnload/OnLoad 重建。

### 13.3 失败行为

| 失败位置 | 结果 |
| --- | --- |
| 文件不能解析 | frame 记录错误，各插件继续使用当前生效配置 |
| 候选解码或校验失败 | 不替换、不调用生命周期，返回具体错误 |
| 命令修改的保存失败 | Update 返回错误，不应用候选值 |
| 排空失败 | 保持业务入口关闭，报告未能安全停止，不替换或卸载资源 |
| OnDisable 失败 | 不继续卸载或替换，不宣称已经安全禁用 |
| OnUnload 失败 | 不继续加载新资源，报告不可用，保留故障信息 |
| OnLoad 失败 | 不启用；OnLoad 清理本次部分资源，保留新配置供修正 |
| OnEnable 失败 | 不开放业务入口；清理本次启用任务，已加载资源按状态保留 |

这里的“继续使用旧配置”只适用于尚未开始破坏旧运行资源的阶段。一旦进入禁用、卸载并失败，不能简单把状态标回“正常运行”。

不自动回滚旧配置或反复重试。frame 展示“已保存、未应用”“应用失败”等状态，不把文件存在当成插件工作正常。

管理员直接编辑文件时，文件已经是新内容，校验失败也不自动改回旧文件；SDK 保留旧的生效配置并记录错误。命令路径则先校验后保存，避免把已知非法值写进去。

如果文件中某插件配置段被删除，究竟恢复默认值、视为未配置还是触发卸载，涉及 frame 配置文件语义，本设计不把删除动作自动解释成生命周期命令。实现该文件格式时再明确，初期至少应明确报告缺失，避免静默卸载插件。

## 14. 通信包装的组织方式

### 14.1 business 声明，internal/business 包装

以消息业务为例：

| 文件 | 内容 |
| --- | --- |
| `business/message/ability.go` | 插件调用、frame 实现的业务接口 |
| `business/cdn/ability.go` | 插件调用、frame 实现的 CDN 媒体上传和下载接口 |
| `internal/business/message/client.go` | 实现业务接口，把调用发送到 gRPC |
| `internal/business/message/server.go` | 实现生成的 gRPC 服务，把请求交给业务接口 |
| `internal/business/cdn/client.go` | 分块发送 CDN 上传流并将下载 RPC 包装为 `io.ReadCloser` |
| `internal/business/cdn/server.go` | 将上传 RPC 转换为 `io.Reader`，将 frame 下载流转发为 gRPC 服务端流 |
| `internal/business/registry.go` | 集中登记接口类型、插件端客户端构造及 frame 端服务注册 |
| `internal/rpc/message/*.pb.go` | Buf 生成的通信数据与服务定义 |
| `internal/rpc/cdn/*.pb.go` | Buf 生成的 CDN 上传和下载流式服务与通信数据 |
| `types/cdn/cdn.pb.go` | Buf 生成的 CDN 上传元数据、结果和下载参数类型 |

客户端实现的方法只做必要的请求装配、context 传递和错误处理。服务端取出公共 Message，交给 frame 注入的业务实现，返回公共 Receipt。

插件注入和 `frame.NewServices` 共用同一份业务注册表。新增平台业务时，只在注册表登记接口类型、客户端构造和服务注册方法，不再分别维护插件字段映射与 frame 服务清单。会话租约和插件间能力调用仍单独注册，因为它们按具体插件连接绑定，不属于共享平台业务实现。

业务接口与 RPC 方法应有明确对应关系。当前 SDK 定义 `Send`、`Revoke` 两个公开消息操作，不包含旧 RPC 的 `Forward`。拍一拍通过 Message.data 的 Pat 分支表达，使用 Receiver 和 Pat.To 指定会话与被拍用户，通过 Send 返回公共 Receipt；引用回复通过 Message.Quote 表达。Message.Quote 直接复用 Message，与 Text、Image、Video、Emoji 等正文并存，服务端消息 ID 统一使用 uint64；同步 Core 引用元数据时不新增 protobuf 字段或 RPC，复用现有字段承载 QuoteReference，图片、视频和表情仍只使用 Quote.ID 作为 referID。如将来确认需要转发，必须先确定公开方法与消息返回语义，再同步能力接口、RPC 和双向包装；不保留不会被调用的占位方法。

### 14.2 control 与业务回调分开

插件控制 RPC 负责 Describe、Initialize、CheckConfig、ApplyConfig、Load、Enable、Disable、Unload 等运行管理。首次初始化后先检查并安装配置，再 Load；已加载实例的 ApplyConfig 才触发生命周期重载。

插件业务 RPC 分别负责 Observe、Consume、Command、Capability、LeaseExpired。会话 Acquire/Renew/Release 与全局能力 Call 是插件到 frame 的反向服务；观察与消费采用不同入口，不让同一个 HandleEvent 请求隐含两种返回语义。

这些入口只是一组清晰职责，不意味着要建立不同进程或不同物理连接。优先复用 go-plugin 建立的连接，不为每个业务包单独建连接池。

`internal/transport` 只处理 go-plugin 的握手、插件配对、broker 和连接关闭。调用方通过注册函数装配服务，底层不依赖公开 plugin 包。

### 14.3 错误与日志

错误直接使用 `status.Error(codes.X, reason)`，调用方通过 `status.Code(err)` 判断，不维护自定义 Category 或 Encode/Decode 对照表。RPC 边界只将 context 取消/超时归一化为标准状态；未分类的内部错误记录日志并返回脱敏 Internal。撤回等既有响应里的 code/message 保留，业务非零状态不能直接强转为 gRPC code。

普通插件回调 panic 可以在实际执行回调的 goroutine 边界转换成错误。不能声称 SDK 能捕获插件自行启动的所有 goroutine panic，也不把超时处理包装成永远无法回收的后台 goroutine。

日志桥接放在 `internal/logging`，插件正常使用 slog。插件 slog 经 hclog 结构化通道进入 frame，再由接收端桥接到 frame 已配置的 slog；无需 LogOutput 配置或私有日志 RPC。插件固定身份由 SDK 补充，不要求业务代码为每条日志手工补充 ID。

## 15. 哪些地方确实需要并发处理

并发方案由真实调用关系推出，而不是看到共享字段就叠加 Mutex、RWMutex、atomic 和 channel。

| 场景 | 是否真实并发 | 最小处理方式 |
| --- | --- | --- |
| 同一插件处理多条消息 | 是，多个事件链 | 允许业务并发，插件保护自身可变业务状态 |
| 同主题的观察与消费回调 | 是，两条投递路径 | 分别调用，插件协调共享资源 |
| 业务回调与配置重载 | 是，控制请求可在处理消息时到达 | 入口开关、在途计数、排空后替换 |
| Snapshot 被多个回调只读访问 | 是，但不修改 | 加载周期内直接读，不每次深拷贝 |
| 插件自行修改 Snapshot | 可能，由插件代码决定 | 插件负责同步，SDK 不伪装成自动安全 |
| 一次命令的参数对象 | 可以做到不共享 | 每次创建新对象，不添加命令全局锁 |
| 初始化能力字段 | 初始化完成后固定 | 启动阶段注入，不加常驻写锁 |
| 单实例连接的正常 RPC | 业务调用会并发 | 使用连接库已有并发能力，不额外建连接池 |
| 文件保存触发监听通知 | 必然发生 | 比较已知或待应用内容，抑制重复重载 |
| 同一管理员同时用两个入口编辑 | 不作为常规需求 | 不设计版本协商、合并和回滚协议 |

一个插件实例的生命周期控制串行执行即可。状态锁只保护状态与计数，不跨越用户回调或网络请求。

先关闭入口再等待在途调用结束，避免一边等待、一边继续加入新调用。具体使用 Mutex 加计数与完成通知，还是已有的生命周期调度机制，应以最少状态完成这一约束，不同时维护几套等价状态。

frame 侧暂停路由后，已经取得旧路由结果的调用仍可能到达，所以插件 SDK 的本地入口检查有实际必要。它不是再加一套插件调度器，只是拒绝已不允许进入的调用。

插件自己启动的后台任务由插件等待退出，SDK 无法自动枚举所有 goroutine。生命周期约定必须说明这一点，而不是添加一个看似能管理所有任务的全局容器。

## 16. 会话租约与插件间能力调用的归属

本节根据本轮确认结果冻结当前规则，两个框架能力均随本次 SDK 一起实现。

### 16.1 会话劫持

- 插件入口：根级公开包 `session.Ability`，通过字段声明、注入使用
- 公共数据：`types/session` 中的会话标识、结果等实际需要的数据
- 通信包装：`internal/session` 与 `internal/rpc/session`
- 会话表、匹配及过期：SDK 的 frame.Services，共享一个 frame 进程内的 Hub

会话租约以联系人 username 为目标，群也是联系人，整个群的成员共享同一会话。Acquire 必须指定正数有效时长；已有有效租约时直接返回 AlreadyExists，不抢占。同一持有插件通过 Renew 显式续期，消息成功处理不自动续期。Renew/Release 绑定真实插件连接，不能操作其他插件的租约。

租约只限制有明确会话的事件消费者：普通 Message 使用入站 Sender、出站 Receiver，撤回和拍一拍优先使用 Conversation，群事件使用群用户名。机器人系统和联系人事件没有聊天会话，正常进入消费链。持有者仍需声明匹配的消费订阅，其他消费者不发起 RPC。观察者照常接收，命令沿正常命令路由处理。frame 可用 Services.SessionHolder 提前选择持有者，Client.Consume 也在发送前检查。

到期先删除租约，再直接调用持有插件的可选 LeaseExpirationHandler.OnLeaseExpired(ctx, lease)。这不是普通订阅事件，也不参与消费者链；不需要额外的事件主题、分发分支或每次申请都注册回调。通知属于在途业务，禁用及重载会等待已进入的通知真正返回。它是进程存活时的尽力通知，失败写日志、不重试，不能阻止其他插件重新申请；主动释放、禁用、卸载、重载和断连清理不发到期通知。

### 16.2 插件间调用

- 调用入口：根级公开包 `capability.Ability`
- 提供者声明与回调：公开 `plugin` 包中的可选接口
- 提供能力的名称和说明：随 Describe 上报，用于 frame 建索引
- 请求和结果：直接使用 `types/capability` 中的公开 proto 类型
- 服务发现和目标选择：SDK 的共享 frame.Services，frame 应用复用其事实
- RPC 封装：`internal/capability` 与 `internal/rpc/capability`

不把 `internal/rpc/plugin.CapabilityRequest` 暴露在插件回调签名中。RPC 外壳和插件需要处理的业务请求是两种职责，可以让前者引用后者。

全局能力名映射到一个提供者：Priority 数字小者胜，同值按插件 ID 稳定排序，重复时输出包含候选和胜者的警告。胜者未启用或调用失败直接报错，不自动改投另一个插件；连接移除后重建映射。禁止经路由调用自身能力。跨插件组合调用必须传递同一调用 context，避免业务构造环形调用；框架给单次能力转发增加 30 秒预算，不增加分布式调用编排。

请求是 Name、Payload、Format，结果是 Payload、Format，直接使用 types/capability 的 proto 类型。格式标识必填，请求和结果各限制为 4 MiB；大媒体走平台业务能力，不塞进通用内联载荷。提供者通过 Capabilities 和 OnCapability 声明与处理，Describe 上报的是提供能力，没有宿主业务权限清单。

## 17. 当前代码如何逐步调整

下表保留重构顺序供后续维护者理解，核心部分及本轮新增框架能力已实现，实际接入以使用指南为准。

| 顺序 | 当前代码 | 目标调整 |
| --- | --- | --- |
| 1 | `proto/types/plugin/plugin.proto` | 加入 Priority、Next，完善事件；移除“需要调用的能力”声明用途 |
| 2 | `proto/internal/rpc/plugin/plugin.proto` | 公共 Descriptor、命令描述迁入 types；区分 Observe/Consume；Start/Stop 改为 Enable/Disable；增加配置检查与应用 |
| 3 | `plugin/types.go` | 直接声明公开插件接口，删除生成模型的新类型包装 |
| 4 | `plugin/config.go`、`internal/plugin/config.go` | Config[T] 的公开类型及私有管理方法归 plugin；增加独立 Snapshot，允许未完成的默认模板 |
| 5 | `internal/plugin/runtime.go` | 生命周期与配置调度移到 plugin 的私有实现；内部目录留下 RPC 适配 |
| 6 | `business/*/wrapper.go` | RPC 客户端、服务端移入 internal/business 对应业务包 |
| 7 | `business/*/ability.go` | 保留业务接口，去掉全局 Instance，完成字段注入 |
| 8 | 旧能力权限定义 | 删除宿主业务能力授权清单和检查；保留命令 owner/user 执行范围及提供能力声明 |
| 9 | `internal/command` | 接入 Kong，生成公开命令描述，每次独立解析 |
| 10 | 新增 `frame`、`internal/frame` | frame 通过公开入口完成双向通信和插件调用 |
| 11 | 独立实现任务 | 按《SDK实现方案》完成会话租约、插件间调用及 frame 集成 |

迁移 proto 时直接面向新契约设计，不保留旧项目兼容层。每一步重新生成并检查编译，不能先搬完所有文件再处理循环依赖。

特别需要处理当前代码中的几个具体问题：

- `type Config[T] internalplugin.Config[T]` 不继承原类型方法，不能作为隐藏实现的通用办法
- `NewConfig` 不能吞掉错误并返回内部类型；公开函数的返回值应是公开 Config[T]
- `Serve` 应接收公开 Plugin，不能要求用户理解内部 Plugin 类型
- 当前 EventHandler 只返回 error，无法表达已确认的消费结果，需要替换为两个明确回调
- 当前 Config.Snapshot 方法只是值拷贝，不能满足正式配置与公开工作副本隔离的要求
- 当前 Unload 的终态语义不适合同一对象重载，需要与进程关闭拆开
- 当前 OnStart 的 WithoutCancel 不能替代可取消的启用期 context
- `TestInterface` 等试写声明不应进入最终公开 API
- 内部通用错误保护等辅助函数若不需要被用户调用，应在实现整理时收回内部，保留真正有用的公共错误接口

## 18. 实现时怎样验收

不为目录名字或简单转发写镜像测试，重点验证真实的跨包、并发与生命周期行为。

| 验收方向 | 必须覆盖的行为 |
| --- | --- |
| 公共边界 | 外部插件模块仅导入公开包就能编写；外部 frame 模块不导入 internal 就能调用 |
| 数据复用 | RPC 内部直接引用公共类型，没有第二套联系人、消息转换模型 |
| 能力注入 | 命名字段、匿名嵌入都能调用；未导出字段明确报错；无权限清单和授权依赖 |
| 生命周期 | 两对接口的缺项能诊断；启用、禁用可重复；卸载后可以重新加载 |
| 双模式订阅 | 同一主题两个模式分别调用；消费者停止不影响观察者 |
| 消费链 | Priority 升序；四种 handled/error/Next 组合正确 |
| 命令 | 主命令冲突、别名冲突、管理员范围、未知命令提示；并发参数互不覆盖 |
| 默认配置 | 缺失必填值的模板能上报，但无法绕过首次加载校验 |
| 文件变更 | 只改一个插件只应用该插件；全部检查时不变化的跳过；注释变化不重载 |
| 配置失败 | 解码、校验、保存失败不破坏旧实例；加载失败不自动回滚 |
| Snapshot 隔离 | 修改嵌套 map、slice、指针不改变内部 config；重载后副本更新 |
| Update | 基于正式配置修改；保存前的重入被拒绝；返回不等待自身回调排空；保存通知不重复重载 |
| 排空 | 多个在途业务调用存在时不提前卸载；新调用无法穿过关闭的入口 |
| 取消 | 超时不能伪装成处理函数退出；启用期任务能取消并由插件等待结束 |

Go 修改完成后，在 SDK 子仓库执行 gofmt 和 `go test ./...`。单独验证模块时可以使用 `GOWORK=off`，避免工作区其他模块掩盖 SDK 的依赖问题。proto 修改同时执行 `task proto:generate` 和 `task proto:lint`，生成产物不得手工修改。

本机按项目约定不运行 race 检查。并发用例使用明确的进入、退出通知控制时序，不依赖随意 sleep 判断结果。需要启动子进程的通信测试要明确关闭连接并等待进程结束。

## 19. 后续实现时再确定的 frame 策略

以下事项不影响本次 SDK 目录和 API 边界，不在这里编造已确定的实现：

- `plugins/config.toml` 的具体外层表结构、配置段被删除的含义
- 插件优先级等管理配置是否允许覆盖元数据，以及修改后的路由索引刷新方式
- 事件队列满时的处理、长期高流量下在途链的限制
- 消息统计需要的投递可靠性、失败重试与存储保证

会话匹配粒度、到期通知、全局同名能力选择及单实例锁路径已经确定，分别见第 16 节与使用指南，不再作为后续待决事项。frame 主进程在启动工作目录下取得 `.run/frame.lock`，插件锁同目录，属于单运行目录范围。

这些策略落实前再按各自业务确认。SDK 本身先完成公开类型、字段注入、清晰的回调契约和双向通信，不提前建设通用容器、消息中间件或复杂控制系统。

后续 agent 的实施顺序、每阶段文件范围、测试要求和完成条件见同目录下的 [SDK实现方案](SDK实现方案.md)。
