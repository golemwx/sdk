package topic

const (
	SystemAll      = "system"            // 所有机器人系统事件
	SystemStart    = "system::start"     // 机器人事件入口已启动
	SystemLogin    = "system::login"     // 已获取登录二维码，等待用户扫码
	SystemLoggedIn = "system::logged_in" // 当前账号登录成功
	SystemReady    = "system::ready"     // 当前账号基础缓存完成初始化
	SystemLogout   = "system::logout"    // 当前账号已登出
	SystemStop     = "system::stop"      // 机器人开始正常停止
)
