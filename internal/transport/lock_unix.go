//go:build unix

package transport

import (
	"os"

	"golang.org/x/sys/unix"
)

// lockFile 在 Unix 上获取不等待的排他文件锁
func lockFile(file *os.File) error {
	return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}

// hideDirectory 在 Unix 上沿用点号目录的隐藏约定
func hideDirectory(directory string) error {
	return nil
}
