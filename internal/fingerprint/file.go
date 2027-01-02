package fingerprint

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
)

func OpenRegular(dir *os.Root, name string, expected fs.FileInfo) (*os.File, error) {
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

func Regular(dir *os.Root, name string, expected fs.FileInfo) (string, int64, error) {
	return RegularTo(dir, name, expected, io.Discard)
}

// RegularTo hashes a stable read and can feed the same bytes to a second consumer.
func RegularTo(dir *os.Root, name string, expected fs.FileInfo, destination io.Writer) (string, int64, error) {
	file, err := OpenRegular(dir, name, expected)
	if err != nil {
		return "", 0, err
	}
	hash := sha256.New()
	size, readErr := io.Copy(io.MultiWriter(hash, destination), file)
	after, statErr := file.Stat()
	closeErr := file.Close()
	if err := errors.Join(readErr, statErr, closeErr); err != nil {
		return "", 0, err
	}
	if size != expected.Size() || after.Size() != size || after.Mode() != expected.Mode() ||
		!after.ModTime().Equal(expected.ModTime()) {
		return "", 0, errors.New("file changed while hashing it")
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), size, nil
}

// Add frames arbitrary bytes (including non-UTF-8 paths) without delimiters.
func Add(hash hash.Hash, fields ...string) {
	var size [8]byte
	for _, field := range fields {
		binary.BigEndian.PutUint64(size[:], uint64(len(field)))
		hash.Write(size[:])
		io.WriteString(hash, field)
	}
}
