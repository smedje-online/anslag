package project

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestConfigurationDefaultsAndOverrides(t *testing.T) {
	minimal := "version: 1\nverification: [{id: build, command: go}]\n"
	cfg, err := parseConfig([]byte(minimal))
	want := []Check{{ID: "build", Command: "go", Args: []string{}, Timeout: 120}}
	if err != nil || !reflect.DeepEqual(cfg.Checks, want) {
		t.Fatalf("minimal config = %+v (%v)", cfg, err)
	}
	modified, err := parseConfig([]byte("# a comment\n" + minimal))
	if err != nil || cfg.Checksum == modified.Checksum || !reflect.DeepEqual(cfg.Checks, modified.Checks) {
		t.Fatalf("comment-only change = %+v (%v)", modified, err)
	}
	cfg, err = parseConfig([]byte("version: 1\nverification: [{id: race, command: go, args: [test, '-race', './...'], timeout: 300}]\n"))
	if err != nil || cfg.Checks[0].Timeout != 300 || !reflect.DeepEqual(cfg.Checks[0].Args, []string{"test", "-race", "./..."}) {
		t.Fatalf("configured override = %+v (%v)", cfg, err)
	}
	if _, err := Load(t.TempDir()); !errors.Is(err, ErrMissing) {
		t.Fatalf("missing configuration = %v", err)
	}
}

func TestConfigurationValidation(t *testing.T) {
	for _, test := range []struct {
		name string
		yaml string
		want string
	}{
		{"empty", "", "YAML document"},
		{"malformed", "version: [", "YAML document"},
		{"multiple", "version: 1\nverification: [{id: x, command: go}]\n---\n", "exactly one"},
		{"missing version", "verification: [{id: x, command: go}]", "version"},
		{"quoted version", "version: '1'\nverification: [{id: x, command: go}]", "integer"},
		{"unsupported version", "version: 2", "unsupported version"},
		{"empty list", "version: 1\nverification: []", "non-empty list"},
		{"unknown key", "version: 1\nchecks: []", `unknown field "checks"`},
		{"duplicate mapping key", "version: 1\nversion: 1", `duplicate field "version"`},
		{"duplicate command key", "version: 1\nverification: [{id: x, command: go, command: go}]", `duplicate field "command"`},
		{"duplicate id", "version: 1\nverification: [{id: x, command: go}, {id: x, command: go}]", "duplicate verification ID"},
		{"invalid id", "version: 1\nverification: [{id: '../UP', command: go}]", "id must"},
		{"id coerced to string", "version: 1\nverification: [{id: 42, command: go}]", "id must"},
		{"blank command", "version: 1\nverification: [{id: x, command: '  '}]", "command must"},
		{"non-string command", "version: 1\nverification: [{id: x, command: true}]", "command must"},
		{"args not list", "version: 1\nverification: [{id: x, command: go, args: test}]", "args must"},
		{"arg wrong type", "version: 1\nverification: [{id: x, command: go, args: [null]}]", "args must"},
		{"timeout zero", "version: 1\nverification: [{id: x, command: go, timeout: 0}]", "timeout"},
		{"timeout negative", "version: 1\nverification: [{id: x, command: go, timeout: -1}]", "timeout"},
		{"timeout quoted", "version: 1\nverification: [{id: x, command: go, timeout: '20'}]", "timeout"},
		{"timeout overflow", "version: 1\nverification: [{id: x, command: go, timeout: 9223372037}]", "timeout"},
		{"ambiguous octal", "version: 1\nverification: [{id: x, command: go, timeout: 0120}]", "timeout"},
		{"unknown check key", "version: 1\nverification: [{id: x, command: go, cwd: ..}]", "unknown field"},
		{"anchors and alias", "version: 1\nverification: [&a {id: x, command: go}, *a]", "anchor or alias"},
		{"reuse string", "version: 1\nverification: [{id: x, command: go, reuse: 'true'}]", "unquoted boolean"},
		{"reuse numeric", "version: 1\nverification: [{id: x, command: go, reuse: 1}]", "unquoted boolean"},
		{"reuse YAML 1.1", "version: 1\nverification: [{id: x, command: go, reuse: yes}]", "unquoted boolean"},
		{"reuse null", "version: 1\nverification: [{id: x, command: go, reuse: null}]", "unquoted boolean"},
		{"inputs unknown", "version: 1\ninputs: {paths: []}\nverification: [{id: x, command: go}]", "unknown field"},
		{"inputs null", "version: 1\ninputs: null\nverification: [{id: x, command: go}]", "expected a mapping"},
		{"outside input", "version: 1\ninputs: {files: [../secret]}\nverification: [{id: x, command: go}]", "repository-relative"},
		{"absolute input", "version: 1\ninputs: {files: [/secret]}\nverification: [{id: x, command: go}]", "repository-relative"},
		{"invalid environment name", "version: 1\ninputs: {environment: [A=B]}\nverification: [{id: x, command: go}]", "portable environment"},
		{"duplicate environment name", "version: 1\ninputs: {environment: [A, A]}\nverification: [{id: x, command: go}]", "duplicate"},
		{"non-string input", "version: 1\ninputs: {files: [true]}\nverification: [{id: x, command: go}]", "only strings"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseConfig([]byte(test.yaml))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestConfigurationReuseAndInputs(t *testing.T) {
	cfg, err := parseConfig([]byte(`version: 1
inputs: {files: [.env.test, config/test.json], environment: [GOOS, GOARCH]}
verification:
  - {id: opted-in, command: go, reuse: true}
  - {id: opted-out, command: go, reuse: false}
  - {id: default, command: go}
`))
	want := Inputs{Files: []string{".env.test", "config/test.json"}, Environment: []string{"GOOS", "GOARCH"}}
	if err != nil || len(cfg.Checks) != 3 || !cfg.Checks[0].Reuse || cfg.Checks[1].Reuse || cfg.Checks[2].Reuse ||
		!reflect.DeepEqual(cfg.Inputs, want) {
		t.Fatalf("unexpected reuse configuration: %+v (%v)", cfg, err)
	}
}
