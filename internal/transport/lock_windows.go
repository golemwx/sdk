package transport

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile 在 Windows 上获取不等待的排他文件锁
func lockFile(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0, 1, 0, &windows.Overlapped{})
}

// hideDirectory 为点号目录补充 Windows 隐藏属性，保留已有文件属性
func hideDirectory(directory string) error {
	path, err := windows.UTF16PtrFromString(directory)
	if err != nil {
		return err
	}
	attributes, err := windows.GetFileAttributes(path)
	if err != nil {
		return err
	}
	return windows.SetFileAttributes(path, attributes|windows.FILE_ATTRIBUTE_HIDDEN)
}
