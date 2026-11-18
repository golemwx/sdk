// Package frame 提供单插件连接及同部署框架服务
package frame

import "context"

// Callbacks 绑定当前插件的配置保存及路由通知，不包含业务服务或进程选项
type Callbacks struct {
	SaveConfig  func(context.Context, []byte) error // 保存本插件完整配置段，不等待重载
	BeforeApply func(context.Context) error         // 自动应用前暂停 frame 路由
	AfterApply  func(error)                         // 自动应用后更新状态，不能在此回调内同步 Close
}
