package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type response struct {
	SchemaVersion int             `json:"schema_version"`
	Command       string          `json:"command"`
	OK            bool            `json:"ok"`
	Data          json.RawMessage `json:"data"`
	Error         *commandError   `json:"error"`
}

func invoke(args ...string) (int, string, string) {
	var out, diagnostics bytes.Buffer
	code := Run(args, &out, &diagnostics)
	return code, out.String(), diagnostics.String()
}

func invokeJSON(t *testing.T, wantCode int, command string, args ...string) response {
	t.Helper()
	code, out, stderr := invoke(args...)
	var result response
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("invalid JSON: %v\nstdout: %s\nstderr: %s", err, out, stderr)
	}
	if code != wantCode || stderr != "" || result.SchemaVersion != 1 || result.Command != command || result.OK != (code == 0) {
		t.Fatalf("unexpected result: exit=%d, stdout=%s, stderr=%s", code, out, stderr)
	}
	if code == 0 {
		if result.Error != nil || len(result.Data) == 0 {
			t.Fatalf("invalid success: %s", out)
		}
	} else if result.Error == nil || result.Error.ExitCode != code || result.Error.Message == "" || len(result.Data) != 0 {
		t.Fatalf("invalid failure: %s", out)
	}
	return result
}

func TestHelpAndVersionWithoutGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Chdir(t.TempDir())
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"default help", nil, "Commands:"},
		{"root help", []string{"--help"}, "Commands:"},
		{"version help", []string{"version", "--help"}, "Usage: anslag version"},
		{"status help", []string{"status", "--help"}, "Usage: anslag status"},
		{"version", []string{"version"}, "anslag 0.1.0-dev\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, out, stderr := invoke(test.args...)
			if code != 0 || !strings.Contains(out, test.want) || stderr != "" {
				t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out, stderr)
			}
			for _, unavailable := range []string{" verify ", " review ", " export "} {
				if strings.Contains(out, unavailable) {
					t.Fatalf("help advertises unavailable command: %s", out)
				}
			}
		})
	}
	got := invokeJSON(t, 0, "version", "--json", "version")
	if string(got.Data) != `{"version":"0.1.0-dev"}` {
		t.Fatalf("version data: %s", got.Data)
	}
	for _, command := range []string{"anslag", "version", "status"} {
		t.Run(command+" JSON help", func(t *testing.T) {
			args := []string{"--json", "--help"}
			if command != "anslag" {
				args = append(args, command)
			}
			got := invokeJSON(t, 0, command, args...)
			if !strings.HasPrefix(string(got.Data), `{"help":"Usage: anslag`) {
				t.Fatalf("help data: %s", got.Data)
			}
		})
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, test := range []struct {
		name    string
		args    []string
		command string
	}{
		{"unknown command", []string{"verify"}, "anslag"},
		{"unknown option", []string{"status", "--force"}, "status"},
		{"unexpected argument", []string{"version", "extra"}, "version"},
		{"multiple commands", []string{"status", "version"}, "status"},
		{"unsupported verbose", []string{"version", "--verbose"}, "version"},
		{"help with invalid option", []string{"status", "--help", "--unknown"}, "status"},
		{"option value", []string{"status", "--json=true"}, "status"},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, out, stderr := invoke(test.args...)
			if code != 2 || out != "" || !strings.HasPrefix(stderr, "Error:") {
				t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out, stderr)
			}
			json := invokeJSON(t, 2, test.command, append(test.args, "--json")...)
			if stderr != "Error: "+json.Error.Message+"\n" || !strings.Contains(json.Error.Message, "Run anslag") {
				t.Fatalf("unexpected invocation error: %q, JSON: %q", stderr, json.Error.Message)
			}
		})
	}
}

func TestMissingGit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	got := invokeJSON(t, 2, "status", "status", "--json")
	if !strings.Contains(got.Error.Message, "Install Git") || !strings.Contains(got.Error.Message, "PATH") {
		t.Fatalf("missing Git message: %s", got.Error.Message)
	}
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, errors.New("test write failure") }

func TestOutputFailure(t *testing.T) {
	var stderr bytes.Buffer
	if code := Run([]string{"version"}, failedWriter{}, &stderr); code != 3 || stderr.String() != "Error: Could not write the result.\n" {
		t.Fatalf("exit=%d, stderr=%q", code, stderr.String())
	}
}
