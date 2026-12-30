package project

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/smedje-online/anslag/internal/fingerprint"
	"go.yaml.in/yaml/v4"
)

const configName = "anslag.yaml"
const maxConfigSize = 1 << 20
const DefaultTimeout = 120

var ErrMissing = errors.New("anslag.yaml was not found at the repository root")

type Config struct {
	Checksum string
	Checks   []Check
	Inputs   Inputs
}

type Inputs struct {
	Files       []string
	Environment []string
}

type Check struct {
	ID      string   `json:"id"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Timeout int64    `json:"timeout_seconds"`
	Reuse   bool     `json:"reuse"`
}

func CanonicalRoot(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

// Load reads and hashes the exact bytes that are parsed. Callers select
// commands from this snapshot, not from a later read of the file.
func Load(root string) (Config, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return Config{}, fmt.Errorf("open repository root: %w", err)
	}
	defer dir.Close()
	if _, err := dir.Lstat(configName); errors.Is(err, fs.ErrNotExist) {
		return Config{}, ErrMissing
	} else if err != nil {
		return Config{}, fmt.Errorf("locate %s: %w", configName, err)
	}
	info, err := dir.Stat(configName)
	if err != nil || !info.Mode().IsRegular() {
		return Config{}, errors.New("anslag.yaml must resolve to a readable regular file within the repository")
	}
	file, err := fingerprint.OpenRegular(dir, configName, info)
	if err != nil {
		return Config{}, fmt.Errorf("open %s: %w", configName, err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxConfigSize+1))
	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", configName, err)
	}
	if len(data) > maxConfigSize {
		return Config{}, errors.New("anslag.yaml exceeds the 1 MiB configuration limit")
	}
	return parseConfig(data)
}

func parseConfig(data []byte) (Config, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var doc, extra yaml.Node
	if err := decoder.Decode(&doc); err != nil {
		return Config{}, fmt.Errorf("anslag.yaml must contain one valid YAML document: %w", err)
	}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return Config{}, errors.New("anslag.yaml must contain exactly one valid YAML document")
	}
	if len(doc.Content) != 1 {
		return Config{}, errors.New("anslag.yaml must contain a configuration mapping")
	}
	fields, err := mapping(doc.Content[0], "version", "verification", "inputs")
	if err != nil {
		return Config{}, fmt.Errorf("anslag.yaml: %w", err)
	}
	if version, ok := integer(fields["version"]); !ok {
		return Config{}, errors.New("anslag.yaml: version is required and must be an integer")
	} else if version != 1 {
		return Config{}, errors.New("anslag.yaml: unsupported version; supported version is 1")
	}
	list := fields["verification"]
	if !nodeIs(list, yaml.SequenceNode, "!!seq") || len(list.Content) == 0 {
		return Config{}, errors.New("anslag.yaml: verification must be a non-empty list")
	}
	cfg := Config{Checksum: fmt.Sprintf("%x", sha256.Sum256(data))}
	if inputs, ok := fields["inputs"]; ok {
		cfg.Inputs, err = parseInputs(inputs)
		if err != nil {
			return Config{}, fmt.Errorf("anslag.yaml: inputs: %w", err)
		}
	}
	seen := make(map[string]bool)
	for i, entry := range list.Content {
		check, err := parseCheck(entry)
		if err != nil {
			return Config{}, fmt.Errorf("anslag.yaml: verification entry %d: %w", i+1, err)
		}
		if seen[check.ID] {
			return Config{}, fmt.Errorf("anslag.yaml: duplicate verification ID %q", check.ID)
		}
		seen[check.ID] = true
		cfg.Checks = append(cfg.Checks, check)
	}
	return cfg, nil
}

var idPattern = regexp.MustCompile(`^[a-z0-9_-]+$`)
var decimalPattern = regexp.MustCompile(`^[+-]?(0|[1-9][0-9]*)$`)
var environmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func ValidCheckID(id string) bool {
	return idPattern.MatchString(id)
}

func parseInputs(node *yaml.Node) (Inputs, error) {
	fields, err := mapping(node, "files", "environment")
	if err != nil {
		return Inputs{}, err
	}
	var inputs Inputs
	for _, field := range []struct {
		name string
		dest *[]string
	}{
		{"files", &inputs.Files},
		{"environment", &inputs.Environment},
	} {
		list, ok := fields[field.name]
		if !ok {
			continue
		}
		if !nodeIs(list, yaml.SequenceNode, "!!seq") {
			return Inputs{}, fmt.Errorf("%s must be a list of strings", field.name)
		}
		seen := make(map[string]bool)
		for _, item := range list.Content {
			if !nodeIs(item, yaml.ScalarNode, "!!str") {
				return Inputs{}, fmt.Errorf("%s must contain only strings", field.name)
			}
			value, key := item.Value, item.Value
			if field.name == "files" {
				if _, err := filepath.Localize(value); err != nil || value == "." ||
					strings.ContainsAny(value, "\\:\x00") {
					return Inputs{}, errors.New("files must contain repository-relative slash-separated file paths")
				}
			} else if !environmentName.MatchString(value) {
				return Inputs{}, errors.New("environment must contain portable environment variable names")
			}
			if runtime.GOOS == "windows" {
				key = strings.ToUpper(key)
			}
			if seen[key] {
				return Inputs{}, fmt.Errorf("%s contains a duplicate entry", field.name)
			}
			seen[key] = true
			*field.dest = append(*field.dest, value)
		}
	}
	return inputs, nil
}

func parseCheck(entry *yaml.Node) (Check, error) {
	check := Check{Args: []string{}, Timeout: DefaultTimeout}
	fields, err := mapping(entry, "id", "command", "args", "timeout", "reuse")
	if err != nil {
		return check, err
	}
	id, command := fields["id"], fields["command"]
	if !nodeIs(id, yaml.ScalarNode, "!!str") || !ValidCheckID(id.Value) {
		return check, errors.New("id must be a non-empty string containing only lowercase ASCII letters, digits, hyphens and underscores")
	}
	if !nodeIs(command, yaml.ScalarNode, "!!str") || strings.TrimSpace(command.Value) == "" || strings.ContainsRune(command.Value, 0) {
		return check, errors.New("command must be a non-empty executable string without NUL characters")
	}
	check.ID, check.Command = id.Value, command.Value
	if args, ok := fields["args"]; ok {
		if !nodeIs(args, yaml.SequenceNode, "!!seq") {
			return check, errors.New("args must be a list of strings")
		}
		for _, arg := range args.Content {
			if !nodeIs(arg, yaml.ScalarNode, "!!str") || strings.ContainsRune(arg.Value, 0) {
				return check, errors.New("args must contain only strings without NUL characters")
			}
			check.Args = append(check.Args, arg.Value)
		}
	}
	if timeout, ok := fields["timeout"]; ok {
		seconds, valid := integer(timeout)
		if !valid || seconds <= 0 || seconds > math.MaxInt64/int64(time.Second) {
			return check, errors.New("timeout must be a positive integer in seconds that fits a Go duration")
		}
		check.Timeout = seconds
	}
	if reuse, ok := fields["reuse"]; ok {
		value := strings.ToLower(reuse.Value)
		if !nodeIs(reuse, yaml.ScalarNode, "!!bool") || value != "true" && value != "false" {
			return check, errors.New("reuse must be true or false (an unquoted boolean)")
		}
		check.Reuse = value == "true"
	}
	return check, nil
}

func mapping(node *yaml.Node, allowed ...string) (map[string]*yaml.Node, error) {
	if !nodeIs(node, yaml.MappingNode, "!!map") {
		return nil, errors.New("expected a mapping without an anchor or alias")
	}
	fields := make(map[string]*yaml.Node)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if !nodeIs(key, yaml.ScalarNode, "!!str") {
			return nil, fmt.Errorf("line %d: expected a string key; merge keys and anchors are not supported", key.Line)
		}
		if fields[key.Value] != nil {
			return nil, fmt.Errorf("line %d: duplicate field %q", key.Line, key.Value)
		}
		known := false
		for _, name := range allowed {
			known = known || name == key.Value
		}
		if !known {
			return nil, fmt.Errorf("line %d: unknown field %q", key.Line, key.Value)
		}
		fields[key.Value] = node.Content[i+1]
	}
	return fields, nil
}

func nodeIs(node *yaml.Node, kind yaml.Kind, tag string) bool {
	return node != nil && node.Kind == kind && node.Anchor == "" && node.ShortTag() == tag
}

func integer(node *yaml.Node) (int64, bool) {
	if !nodeIs(node, yaml.ScalarNode, "!!int") || !decimalPattern.MatchString(node.Value) {
		return 0, false
	}
	n, err := strconv.ParseInt(node.Value, 10, 64)
	return n, err == nil
}
