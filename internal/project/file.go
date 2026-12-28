package project

import (
	"errors"
	"io/fs"
	"os"
)

func openRegular(dir *os.Root, name string, expected fs.FileInfo) (*os.File, error) {
	file, err := dir.OpenFile(name, os.O_RDONLY|nonblockingRead, 0)
	if err != nil {
		return nil, err
	}
	actual, err := file.Stat()
	if err != nil || !actual.Mode().IsRegular() || !os.SameFile(expected, actual) {
		file.Close()
		return nil, errors.New("file changed while opening it; try again")
	}
	return file, nil
}
