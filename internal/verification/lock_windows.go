package verification

import (
	"os"
	"syscall"
	"unsafe"
)

var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

func lockRun(file *os.File, exclusive bool) error {
	const immediately = 1
	const exclusiveLock = 2
	mode := uintptr(immediately)
	if exclusive {
		mode |= exclusiveLock
	}
	var offset syscall.Overlapped
	result, _, err := lockFileEx.Call(file.Fd(), mode, 0, 1, 0, uintptr(unsafe.Pointer(&offset)))
	if result == 0 {
		return err
	}
	return nil
}

// Windows does not support syncing an ordinary directory handle with File.Sync.
func syncRunDirectory(_ *os.Root) error { return nil }
