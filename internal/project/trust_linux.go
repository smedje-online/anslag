package project

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

func trustOwnership(name string, info fs.FileInfo) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("%s must be owned by the effective user; check the user configuration directory and its ownership", name)
	}
	return nil
}
