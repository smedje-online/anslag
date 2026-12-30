package project

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/smedje-online/anslag/internal/fingerprint"
)

// EnvironmentFingerprint returns a single keyed digest, never individual
// values or their digests. Only verify may provision the local key.
func EnvironmentFingerprint(root string, names []string, provision bool) (string, error) {
	if len(names) == 0 {
		return "", nil
	}
	store, err := UserStore(root)
	if err != nil {
		return "", err
	}
	key, err := store.fingerprintKey(provision)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	fingerprint.Add(mac, "anslag-environment-v1", root)
	for _, name := range slices.Sorted(slices.Values(names)) {
		value, present := os.LookupEnv(name)
		fingerprint.Add(mac, name, fmt.Sprint(present), value)
	}
	return fmt.Sprintf("%x", mac.Sum(nil)), nil
}

func (s Store) fingerprintKey(provision bool) ([]byte, error) {
	const name = "evidence.key"
	if provision {
		if err := os.MkdirAll(filepath.Dir(s.dir), 0700); err != nil {
			return nil, err
		}
		if err := os.Mkdir(s.dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	dir, err := s.open()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := dir.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && provision {
		key := make([]byte, sha256.Size)
		rand.Read(key)
		pending := name + "." + strings.ToLower(rand.Text())
		var file *os.File
		file, err = dir.OpenFile(pending, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		defer dir.Remove(pending)
		_, writeErr := file.Write(key)
		if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
			return nil, err
		}
		// Publish only a complete key. A concurrent creator may win.
		if err := dir.Link(pending, name); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		info, err = dir.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("evidence key must be a private regular file")
	}
	if err := trustOwnership(name, info); err != nil {
		return nil, err
	}
	file, err := fingerprint.OpenRegular(dir, name, info)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || runtime.GOOS != "windows" && opened.Mode().Perm()&0077 != 0 {
		return nil, errors.New("could not confirm evidence key permissions")
	}
	key, err := io.ReadAll(io.LimitReader(file, sha256.Size+1))
	if err != nil || len(key) != sha256.Size {
		return nil, errors.New("could not read a complete evidence key")
	}
	return key, nil
}

// FileInputs fingerprints only explicitly named regular files. os.Root
// confines relative symlink resolution, including parent directory links.
func FileInputs(root string, paths []string) (string, error) {
	hash := sha256.New()
	if len(paths) == 0 {
		return fmt.Sprintf("%x", hash.Sum(nil)), nil
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	for _, path := range slices.Sorted(slices.Values(paths)) {
		name, err := filepath.Localize(path)
		if err != nil {
			return "", err
		}
		resolved, err := filepath.EvalSymlinks(filepath.Join(root, name))
		if err != nil {
			return "", err
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || !filepath.IsLocal(relative) {
			return "", errors.New("declared input must stay inside the repository")
		}
		info, err := dir.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("declared input must resolve to a regular repository file")
		}
		target, err := dir.Lstat(relative)
		if err != nil || !os.SameFile(info, target) {
			return "", errors.New("declared input changed while resolving its path")
		}
		digest, _, err := fingerprint.Regular(dir, name, info)
		if err != nil {
			return "", err
		}
		fingerprint.Add(hash, path, filepath.ToSlash(relative), info.Mode().String(), digest)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}
