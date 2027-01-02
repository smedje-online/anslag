package verification

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/smedje-online/anslag/internal/localstore"
	"github.com/smedje-online/anslag/internal/project"
)

const currentName = "current.json"
const currentSchema = 1
const currentLimit = 32 << 20

type currentFile struct {
	SchemaVersion int               `json:"schema_version"`
	Checks        map[string]string `json:"checks"`
}

func readCurrent(dir *os.Root) (currentFile, error) {
	current := currentFile{SchemaVersion: currentSchema, Checks: make(map[string]string)}
	body, err := localstore.Read(dir, currentName, currentLimit)
	if errors.Is(err, fs.ErrNotExist) {
		return current, nil
	}
	if err != nil {
		return current, err
	}
	fields, err := uniqueObject(body)
	var schema int
	if err != nil || len(fields) != 2 || json.Unmarshal(fields["schema_version"], &schema) != nil || schema != currentSchema {
		return current, errors.New("invalid or unsupported evidence reference file")
	}
	checks, err := uniqueObject(fields["checks"])
	if err != nil {
		return current, err
	}
	for id, value := range checks {
		var run string
		if !project.ValidCheckID(id) || json.Unmarshal(value, &run) != nil || !validRunID(run) {
			// A partly valid map cannot establish authority for any key.
			clear(current.Checks)
			return current, errors.New("invalid check or run reference")
		}
		current.Checks[id] = run
	}
	return current, nil
}

// Keep object order immaterial but reject duplicate keys, including escaped
// spellings of the same key. Both levels of current.json are plain objects.
func uniqueObject(body []byte) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	open, err := dec.Token()
	if err != nil || open != json.Delim('{') {
		return nil, errors.New("expected an evidence reference object")
	}
	fields := make(map[string]json.RawMessage)
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok || fields[key] != nil {
			return nil, errors.New("duplicate or invalid evidence reference key")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	if close, err := dec.Token(); err != nil || close != json.Delim('}') {
		return nil, errors.New("incomplete evidence reference object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after evidence reference object")
	}
	return fields, nil
}

func writeCurrent(dir *os.Root, current currentFile) error {
	body, err := json.MarshalIndent(current, "", "  ")
	if err != nil || len(body)+1 > currentLimit {
		return errors.New("could not encode evidence references within the storage limit")
	}
	// Each writer stages a new file beside current.json. An interrupted
	// write cannot publish its temporary file or collide with a later writer.
	temp := currentName + ".pending-" + strings.ToLower(rand.Text())
	if err := localstore.Write(dir, temp, append(body, '\n')); err != nil {
		return err
	}
	defer dir.Remove(temp)
	if err := dir.Rename(temp, currentName); err != nil {
		return err
	}
	return localstore.Sync(dir)
}

func invalidCurrent(err error) decision {
	message := fmt.Sprintf("Could not validate evidence references in %s: %v.", currentName, err)
	return decision{Class: "INVALID", Reason: message, Warning: &Warning{"EVIDENCE_REFERENCES_INVALID", message}}
}
