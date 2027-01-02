// Package localstore contains filesystem operations for local Anslag artifacts.
package localstore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/smedje-online/anslag/internal/fingerprint"
)

func OpenAnslag(root string, create bool) (*os.Root, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"review", "anslag"} {
		next, err := OpenDir(dir, name, create)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

func OpenDir(dir *os.Root, name string, create bool) (*os.Root, error) {
	if create {
		if err := dir.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q must be a directory, not a link or file", name)
	}
	next, err := dir.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := next.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		next.Close()
		return nil, fmt.Errorf("%q changed while opening the directory", name)
	}
	return next, nil
}

func Lock(dir *os.Root, name string, exclusive bool) (*os.File, error) {
	var file *os.File
	var err error = os.ErrExist
	if exclusive {
		file, err = dir.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	}
	if errors.Is(err, os.ErrExist) {
		info, statErr := dir.Lstat(name)
		if statErr != nil {
			return nil, statErr
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("the storage lock must be a regular file")
		}
		if !exclusive {
			file, err = fingerprint.OpenRegular(dir, name, info)
		} else if file, err = dir.OpenFile(name, os.O_RDWR, 0); err == nil {
			actual, statErr := file.Stat()
			if statErr != nil || !os.SameFile(info, actual) {
				file.Close()
				return nil, errors.New("storage lock changed while opening it")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if err := lockFile(file, exclusive); err != nil {
		file.Close()
		return nil, errors.New("storage is busy; retry when the other operation completes")
	}
	return file, nil
}

func Write(dir *os.Root, name string, body []byte) error {
	file, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(body)
	return errors.Join(writeErr, file.Sync(), file.Close())
}

func Read(dir *os.Root, name string, limit int64) ([]byte, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("expected a bounded regular artifact")
	}
	file, err := fingerprint.OpenRegular(dir, name, info)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, errors.New("artifact changed while reading it")
	}
	return data, nil
}

// DecodeOwned rejects unknown fields, duplicates and alternate encodings.
// On-disk JSON is written by Anslag using encoding/json with indentation.
func DecodeOwned(body []byte, value any) error {
	if err := json.Unmarshal(body, value); err != nil {
		return err
	}
	canonical, err := json.Marshal(value)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, body) != nil || !bytes.Equal(canonical, compact.Bytes()) {
		return errors.New("ambiguous or unsupported JSON encoding")
	}
	return nil
}
