package transport

import (
	"os"
	"path/filepath"
	"testing"
)

// TestInstanceLock 验证固定运行目录、互斥及关闭后重新取得锁
func TestInstanceLock(test *testing.T) {
	directory := test.TempDir()
	test.Chdir(directory)
	lock, err := AcquireLock("fixture")
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if _, err := os.Stat(filepath.Join(directory, ".run", "plugin-fixture.lock")); err != nil {
		test.Fatalf("插件锁未写入固定运行目录：%v", err)
	}
	duplicate, err := AcquireLock("fixture")
	if err == nil {
		_ = duplicate.Close()
		test.Fatal("同一运行目录下同插件锁必须互斥")
	}
	if err := lock.Close(); err != nil {
		test.Fatal(err)
	}
	next, err := AcquireLock("fixture")
	if err != nil {
		test.Fatalf("关闭锁句柄后应允许重启：%v", err)
	}
	defer func() { _ = next.Close() }()
}

// TestFrameLock 验证 frame 锁相对可执行文件，与当前工作目录无关
func TestFrameLock(test *testing.T) {
	test.Chdir(test.TempDir())
	lock, err := AcquireFrameLock()
	if err != nil {
		test.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	executable, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(executable), ".run", "frame.lock")); err != nil {
		test.Fatal(err)
	}
	other, err := AcquireFrameLock()
	if err == nil {
		_ = other.Close()
		test.Fatal("同一部署只能有一个 frame 实例")
	}
}
