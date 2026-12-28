package cli

import (
	"os"
	"syscall"
	"unsafe"
)

func isTerminal(file *os.File) bool {
	if file == nil {
		return false
	}
	var settings syscall.Termios
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&settings)))
	return err == 0
}
