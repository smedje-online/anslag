package project

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/smedje-online/anslag/internal/fingerprint"
)

const trustName = "trust.json"
const maxTrustSize = 1 << 20

type TrustRecord struct {
	Root         string    `json:"root"`
	Checksum     string    `json:"sha256"`
	AuthorisedAt time.Time `json:"authorised_at"`
}

type trustFile struct {
	Version int           `json:"version"`
	Records []TrustRecord `json:"records"`
}

type Store struct {
	dir string
}

// UserStore refuses a store in the repository being authorised. Resolve the
// existing portion of the path before creating anything; a user config
// directory can itself be a symlink.
func UserStore(root string) (Store, error) {
	if !utf8.ValidString(root) {
		return Store{}, errors.New("the repository path cannot be stored as UTF-8")
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return Store{}, err
	}
	if !filepath.IsAbs(config) {
		return Store{}, errors.New("the user configuration directory must be absolute")
	}
	config, err = resolveDirectory(config)
	if err != nil {
		return Store{}, err
	}
	dir := filepath.Join(config, "anslag")
	if root != "" {
		relative, err := filepath.Rel(root, dir)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return Store{}, errors.New("the trust store must be outside the repository")
		}
	}
	return Store{dir: dir}, nil
}

func resolveDirectory(path string) (string, error) {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		parent := filepath.Dir(path)
		if parent == path {
			return "", err
		}
		canonical, err := resolveDirectory(parent)
		if err != nil {
			return "", err
		}
		return filepath.Join(canonical, filepath.Base(path)), nil
	} else if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func (s Store) open() (*os.Root, error) {
	info, err := os.Lstat(s.dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || otherWritable(info) {
		return nil, errors.New("the Anslag configuration directory must be a user-controlled directory, not a link")
	}
	if err := trustOwnership("the Anslag configuration directory", info); err != nil {
		return nil, err
	}
	dir, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, err
	}
	opened, err := dir.Stat(".")
	if err != nil || !os.SameFile(info, opened) || otherWritable(opened) {
		dir.Close()
		return nil, errors.New("trust directory changed while opening it; try again")
	}
	if err := trustOwnership("the Anslag configuration directory", opened); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

func otherWritable(info fs.FileInfo) bool {
	return runtime.GOOS != "windows" && info.Mode().Perm()&0022 != 0
}

func (s Store) List() ([]TrustRecord, error) {
	dir, err := s.open()
	if errors.Is(err, fs.ErrNotExist) {
		return []TrustRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return readTrust(dir)
}

func (s Store) State(root, checksum string) (string, error) {
	records, err := s.List()
	if err != nil {
		return "unavailable", err
	}
	for _, record := range records {
		if record.Root == root {
			if record.Checksum == checksum {
				return "authorised", nil
			}
			return "outdated", nil
		}
	}
	return "untrusted", nil
}

func (s Store) Authorise(root, checksum string) error {
	return s.update(root, &TrustRecord{root, checksum, time.Now().UTC()})
}

func (s Store) Revoke(root string) error {
	return s.update(root, nil)
}

func trustFileInfo(dir *os.Root) (fs.FileInfo, error) {
	info, err := dir.Lstat(trustName)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || otherWritable(info) {
		return nil, errors.New("trust.json must be a user-controlled regular file")
	}
	return info, trustOwnership(trustName, info)
}

func readTrust(dir *os.Root) ([]TrustRecord, error) {
	info, err := trustFileInfo(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []TrustRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	file, err := fingerprint.OpenRegular(dir, trustName, info)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || otherWritable(opened) {
		return nil, errors.New("trust.json changed while opening it; try again")
	}
	if err := trustOwnership(trustName, opened); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTrustSize+1))
	if err != nil {
		return nil, err
	}
	var store trustFile
	invalid := errors.New("invalid trust.json; restore a trusted backup or remove the invalid file and authorise again")
	if len(data) > maxTrustSize || json.Unmarshal(data, &store) != nil || store.Version != 1 || store.Records == nil {
		return nil, invalid
	}
	// This is an Anslag-owned file. Verify its format (ignoring whitespace)
	// rather than accepting ambiguous JSON, e.g. duplicate object fields.
	var compact bytes.Buffer
	canonical, err := json.Marshal(store)
	if err != nil || json.Compact(&compact, data) != nil || !bytes.Equal(compact.Bytes(), canonical) {
		return nil, invalid
	}
	seen := make(map[string]bool)
	for _, record := range store.Records {
		checksum, err := hex.DecodeString(record.Checksum)
		if !filepath.IsAbs(record.Root) || filepath.Clean(record.Root) != record.Root ||
			len(checksum) != 32 || err != nil || record.AuthorisedAt.IsZero() || seen[record.Root] {
			return nil, invalid
		}
		seen[record.Root] = true
	}
	return store.Records, nil
}

func (s Store) update(repository string, grant *TrustRecord) error {
	if grant != nil {
		if err := os.MkdirAll(filepath.Dir(s.dir), 0700); err != nil {
			return err
		}
		if err := os.Mkdir(s.dir, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	dir, err := s.open()
	if grant == nil && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := trustFileInfo(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	const lockName = "trust.lock"
	lock, err := dir.OpenFile(lockName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, fs.ErrExist) {
		return errors.New("trust store is locked; retry after the other trust operation finishes")
	}
	if err != nil {
		return err
	}
	defer dir.Remove(lockName)
	if err := lock.Close(); err != nil {
		return err
	}
	records, err := readTrust(dir)
	if err != nil {
		return err
	}
	previous := len(records)
	records = slices.DeleteFunc(records, func(record TrustRecord) bool { return record.Root == repository })
	if grant == nil && len(records) == previous {
		return nil
	}
	if grant != nil {
		records = append(records, *grant)
	}
	slices.SortFunc(records, func(a, b TrustRecord) int { return strings.Compare(a.Root, b.Root) })
	data, err := json.MarshalIndent(trustFile{1, records}, "", "  ")
	if err != nil || len(data)+1 > maxTrustSize {
		return errors.New("could not encode trust.json within the trust storage limit")
	}
	// A temporary file in the same directory allows replacement without
	// truncating the old store. Exclusive create also rejects existing links.
	const pending = "trust.json.pending"
	file, err := dir.OpenFile(pending, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("create pending trust file: %w", err)
	}
	defer dir.Remove(pending)
	_, writeErr := file.Write(append(data, '\n'))
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	if _, err := trustFileInfo(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return dir.Rename(pending, trustName)
}
