package frame

import (
	"io"

	"github.com/golemwx/sdk/internal/transport"
)

// AcquireInstanceLock 获取 frame 可执行文件旁 .run/frame.lock 的部署实例锁
//
// 主进程启动时调用一次并保持到退出，不要对每个插件连接分别调用
func AcquireInstanceLock() (io.Closer, error) {
	return transport.AcquireFrameLock()
}
