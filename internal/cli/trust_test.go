package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func interactiveInvocation(args []string, response io.Reader) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, response, &out, &errOut, true)
	return code, out.String(), errOut.String()
}

func assertTrustState(t *testing.T, state string) {
	t.Helper()
	value := invokeJSON(t, 0, "status", "status", "--json")
	var data struct {
		State string `json:"trust_state"`
		Valid string `json:"configuration_state"`
	}
	if err := json.Unmarshal(value.Data, &data); err != nil || data.State != state || data.Valid != "valid" {
		t.Fatalf("status: %s (%v); want valid, %q", value.Data, err, state)
	}
}

func TestTrustLifecycle(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	check := fixtureCheck(t, "first", "record", "approved")
	cfg := setChecks(t, repo, check)
	assertTrustState(t, "untrusted")
	assertAbsent(t, repo.root, "sequence")
	verificationJSON(t, context.Background(), 2)

	jsonInput := &countingReader{Reader: strings.NewReader("yes\n")}
	if code, out, stderr := interactiveInvocation([]string{"verify", "--json"}, jsonInput); code != 2 ||
		stderr != "" || !json.Valid([]byte(out)) || jsonInput.reads != 0 {
		t.Fatalf("JSON approval attempted: %d %q %q", code, out, stderr)
	}
	if code, _, prompt := interactiveInvocation([]string{"trust"}, strings.NewReader("\n")); code != 2 ||
		!strings.Contains(prompt, "[y/N]") || !strings.Contains(prompt, `"approved"`) || !strings.Contains(prompt, "timeout 30s") {
		t.Fatalf("default rejection did not show the full configuration: %d %s", code, prompt)
	}
	if content, _ := readTrustFixture(t); content != nil {
		t.Fatal("rejected trust was persisted")
	}
	if code, out, _ := interactiveInvocation([]string{"trust"}, strings.NewReader("yes\n")); code != 0 || !strings.Contains(out, "Authorised") {
		t.Fatalf("approval failed: %d %q", code, out)
	}
	assertTrustState(t, "authorised")
	list := invokeJSON(t, 0, "trust", "trust", "--list", "--json")
	if !strings.Contains(string(list.Data), `"sha256"`) || !strings.Contains(string(list.Data), `"authorised_at"`) {
		t.Fatalf("record lacks checksum or date: %s", list.Data)
	}
	assertAbsent(t, repo.root, "sequence")
	verificationJSON(t, context.Background(), 0)
	before, _ := readTrustFixture(t)

	other := fixture{t, repo.git, t.TempDir()}
	other.init()
	other.write("anslag.yaml", cfg)
	t.Chdir(other.root)
	assertTrustState(t, "untrusted")
	verificationJSON(t, context.Background(), 2)
	assertAbsent(t, other.root, "sequence")

	t.Chdir(repo.root)
	repo.write("anslag.yaml", "# comment-only edit\n"+cfg)
	assertTrustState(t, "outdated")
	verificationJSON(t, context.Background(), 2)
	verificationJSON(t, context.Background(), 0, "--trust-once", "--only", "first")
	if after, _ := readTrustFixture(t); !bytes.Equal(before, after) {
		t.Fatal("one-time authorisation modified an existing trust record")
	}
	assertTrustState(t, "outdated")
	if code, _, prompt := interactiveInvocation([]string{"verify"}, strings.NewReader("Y\n")); code != 0 ||
		!strings.Contains(prompt, "outdated") {
		t.Fatalf("interactive verification could not renew outdated trust: %d %q", code, prompt)
	}
	assertTrustState(t, "authorised")
	repo.write("anslag.yaml", "invalid: [")
	invokeJSON(t, 0, "trust", "trust", "--revoke", "--json")
	repo.write("anslag.yaml", cfg)
	assertTrustState(t, "untrusted")
	t.Chdir(t.TempDir())
	list = invokeJSON(t, 0, "trust", "trust", "--list", "--json")
	if string(list.Data) != `{"records":[]}` {
		t.Fatalf("revoked record still listed: %s", list.Data)
	}
}

type countingReader struct {
	io.Reader
	reads int
}

func (r *countingReader) Read(data []byte) (int, error) {
	r.reads++
	return r.Reader.Read(data)
}

func TestTrustOnceAndInvalidStore(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	setChecks(t, repo, fixtureCheck(t, "first", "record", "once"))
	verificationJSON(t, context.Background(), 0, "--trust-once")
	content, path := readTrustFixture(t)
	if content != nil {
		t.Fatal("one-time trust created a record")
	}
	assertAbsent(t, filepath.Dir(filepath.Dir(path)), "anslag")
	assertTrustState(t, "untrusted")

	for _, invalid := range []string{`{"version":1,"records":[`, `{"version":1,"version":1,"records":[]}`} {
		setTrustFixture(t, path, []byte(invalid))
		assertTrustState(t, "unavailable")
		verificationJSON(t, context.Background(), 2)
		invokeJSON(t, 2, "trust", "trust", "--list", "--json")
		verificationJSON(t, context.Background(), 0, "--trust-once")
		if current, _ := readTrustFixture(t); string(current) != invalid {
			t.Fatal("one-time trust changed the invalid trust store")
		}
	}
}

type readerFunc func([]byte) (int, error)

func (read readerFunc) Read(data []byte) (int, error) { return read(data) }

func TestConfigurationChangeAtApproval(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	original := setChecks(t, repo, fixtureCheck(t, "first", "record", "approved"))
	response := readerFunc(func(data []byte) (int, error) {
		err := os.WriteFile(filepath.Join(repo.root, "anslag.yaml"), []byte(strings.Replace(original, `"approved"`, `"changed"`, 1)), 0600)
		if err != nil {
			return 0, err
		}
		return copy(data, "yes\n"), io.EOF
	})
	code, out, stderr := interactiveInvocation([]string{"verify", "--only", "first"}, response)
	if code != 2 || out != "" || !strings.Contains(stderr, `"approved"`) ||
		strings.Contains(stderr, `"changed"`) || !strings.Contains(stderr, "anslag.yaml changed") {
		t.Fatalf("unexpected authorisation outcome: %d %q %s", code, out, stderr)
	}
	if content, _ := readTrustFixture(t); content != nil {
		t.Fatal("changed configuration was authorised")
	}
	assertAbsent(t, repo.root, "sequence")
	assertAbsent(t, repo.root, "review")
}

func TestRejectTrustStorageInsideRepository(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	setChecks(t, repo, fixtureCheck(t, "first", "record", "bad"))
	local := filepath.Join(repo.root, "project-controlled-config")
	t.Setenv("XDG_CONFIG_HOME", local)
	t.Setenv("APPDATA", local)
	code, _, stderr := interactiveInvocation([]string{"trust"}, strings.NewReader("yes\n"))
	if code != 2 || !strings.Contains(stderr, "outside the repository") {
		t.Fatalf("repository-owned store was not rejected: %d %q", code, stderr)
	}
	assertAbsent(t, repo.root, "project-controlled-config")
}
