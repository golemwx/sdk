package transport

import (
	"fmt"
	"os"
	"path/filepath"
)

// InstanceLock 持有由操作系统在进程退出时释放的排他锁
type InstanceLock struct {
	file *os.File // 锁文件句柄
}

// AcquireLock 在 frame 工作目录的 .run 下按插件固定 ID 获取实例锁
func AcquireLock(id string) (*InstanceLock, error) {
	directory, err := filepath.Abs(".run")
	if err != nil {
		return nil, fmt.Errorf("解析运行目录：%w", err)
	}
	return acquireLock(directory, "plugin-"+id+".lock")
}

// AcquireFrameLock 在 frame 可执行文件旁取得整个部署的 frame 实例锁
func AcquireFrameLock() (*InstanceLock, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return acquireLock(filepath.Join(filepath.Dir(executable), ".run"), "frame.lock")
}

// acquireLock 统一创建隐藏运行目录并持有文件排他锁
func acquireLock(directory, filename string) (*InstanceLock, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("创建插件锁目录：%w", err)
	}
	if err := hideDirectory(directory); err != nil {
		return nil, fmt.Errorf("设置隐藏运行目录：%w", err)
	}
	file, err := os.OpenFile(filepath.Join(directory, filename), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("实例 %s 已在运行或锁不可用：%w", filename, err)
	}
	return &InstanceLock{file: file}, nil
}

// Close 释放锁句柄
func (lock *InstanceLock) Close() error {
	return lock.file.Close()
}
