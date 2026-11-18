package plugin

import (
	"context"

	"github.com/golemwx/sdk/internal/fault"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// setFault 记录清理或加载失败，业务入口保持关闭
func (runtime *runtime) setFault(err error) error {
	if err != nil {
		runtime.mu.Lock()
		runtime.fault = true
		runtime.enabled = false
		runtime.mu.Unlock()
	}
	return err
}

// Load 创建加载期资源
func (runtime *runtime) Load(ctx context.Context) error {
	return runtime.control(ctx, func() error { return runtime.load(ctx) })
}

// load 在串行控制流程中加载，失败后保留配置供修复
func (runtime *runtime) load(ctx context.Context) error {
	if !runtime.initialized || runtime.config != nil && !runtime.configReady {
		return status.Error(codes.FailedPrecondition, "连接或配置尚未就绪")
	}
	if runtime.loaded {
		return status.Error(codes.FailedPrecondition, "插件已加载")
	}
	if runtime.config != nil {
		if err := runtime.config.refreshSnapshot(); err != nil {
			return err
		}
	}
	runtime.attempted = true
	if lifecycle, ok := runtime.instance.(Lifecycle); ok {
		if err := fault.Protect("plugin.load", func() error { return lifecycle.OnLoad(ctx) }); err != nil {
			return runtime.setFault(err)
		}
	}
	runtime.loaded = true
	runtime.mu.Lock()
	runtime.fault = false
	runtime.mu.Unlock()
	return nil
}

// Enable 建立一个新的启用周期
func (runtime *runtime) Enable(ctx context.Context) error {
	return runtime.control(ctx, func() error { return runtime.enable(ctx) })
}

// enable 在控制流程中启动工作，context 生命周期不随本次 RPC 返回结束
func (runtime *runtime) enable(ctx context.Context) error {
	if !runtime.loaded || runtime.fault {
		return status.Error(codes.FailedPrecondition, "插件尚未成功加载")
	}
	if runtime.enabled {
		return nil
	}
	period, cancel := context.WithCancel(context.WithoutCancel(ctx))
	if lifecycle, ok := runtime.instance.(EnableLifecycle); ok {
		if err := fault.Protect("plugin.enable", func() error { return lifecycle.OnEnable(period) }); err != nil {
			cancel()
			return runtime.setFault(err)
		}
	}
	runtime.mu.Lock()
	runtime.cancel = cancel
	runtime.needsStop = true
	runtime.enabled = true
	runtime.mu.Unlock()
	return nil
}

// Disable 关闭入口并完成业务与启用期任务排空
func (runtime *runtime) Disable(ctx context.Context) error {
	return runtime.control(ctx, func() error { return runtime.disable(ctx) })
}

// disable 在排空后调用清理回调，失败时不释放加载期资源
func (runtime *runtime) disable(ctx context.Context) error {
	runtime.mu.Lock()
	runtime.enabled = false
	cancel, drained, needsStop := runtime.cancel, runtime.drained, runtime.needsStop
	runtime.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	select {
	case <-drained:
	case <-ctx.Done():
		return runtime.setFault(ctx.Err())
	}
	if needsStop {
		if lifecycle, ok := runtime.instance.(EnableLifecycle); ok {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
			defer cancel()
			if err := fault.Protect("plugin.disable", func() error { return lifecycle.OnDisable(cleanup) }); err != nil {
				return runtime.setFault(err)
			}
		}
		runtime.needsStop = false
	}
	return nil
}

// Unload 释放加载期资源，之后允许再次 Load
func (runtime *runtime) Unload(ctx context.Context) error {
	return runtime.control(ctx, func() error {
		if err := runtime.disable(ctx); err != nil {
			return err
		}
		return runtime.unload(ctx)
	})
}

// unload 在已排空的控制流程中释放资源
func (runtime *runtime) unload(ctx context.Context) error {
	if !runtime.loaded {
		return nil
	}
	if lifecycle, ok := runtime.instance.(Lifecycle); ok {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		if err := fault.Protect("plugin.unload", func() error { return lifecycle.OnUnload(cleanup) }); err != nil {
			return runtime.setFault(err)
		}
	}
	runtime.loaded = false
	return nil
}

// ApplyConfig 首次安装配置或执行完整资源重载，保持原启用状态
func (runtime *runtime) ApplyConfig(ctx context.Context, data []byte) error {
	return runtime.control(ctx, func() error {
		if !runtime.initialized || runtime.config == nil {
			return status.Error(codes.FailedPrecondition, "插件未初始化或未声明配置")
		}
		publish, changed, err := runtime.config.prepare(data)
		if err != nil {
			return err
		}
		defer runtime.config.finish()
		if !changed && runtime.loaded && !runtime.fault {
			return nil
		}
		if !runtime.attempted {
			publish()
			runtime.configReady = true
			return nil
		}
		wasEnabled := runtime.needsStop
		if err := runtime.disable(ctx); err != nil {
			return err
		}
		if err := runtime.unload(ctx); err != nil {
			return err
		}
		publish()
		runtime.configReady = true
		if err := runtime.load(ctx); err != nil {
			return err
		}
		if wasEnabled {
			return runtime.enable(ctx)
		}
		return nil
	})
}
