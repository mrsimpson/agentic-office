package contracttest

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var (
	acpDoubleOnce sync.Once
	acpDoublePath string
	acpDoubleErr  string
)

// ACPDouble builds the test double of an ACP agent harness (tests/acpdouble) once and returns
// the path of its binary. See the package comment of tests/acpdouble for what it does.
func ACPDouble(t testing.TB) string {
	t.Helper()
	acpDoubleOnce.Do(func() {
		acpDoublePath, acpDoubleErr = buildTool(t, "acpdouble")
	})
	if acpDoubleErr != "" {
		t.Fatalf("build the ACP test double: %s", acpDoubleErr)
	}
	return acpDoublePath
}

// HarnessFile writes the settings file of the harness kind into the configuration folder
// configHome (the value of XDG_CONFIG_HOME), with the ACP test double as its program and the extra
// lines of more, and returns the path of the file.
func HarnessFile(t testing.TB, configHome, kind, more string) string {
	t.Helper()
	dir := filepath.Join(configHome, "agentic-office", "client", "harness")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, kind+".yaml")
	if err := os.WriteFile(p, []byte("command: "+ACPDouble(t)+"\n"+more), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

var (
	forwardingJudgeDoubleOnce sync.Once
	forwardingJudgeDoublePath string
	forwardingJudgeDoubleErr  string
)

// ForwardingJudgeDouble builds the test double of a forwarding judge (tests/forwardingjudgedouble,
// the command kind of if-forwarding-judge) once and returns the path of its binary. See the package
// comment of tests/forwardingjudgedouble for its rules.
func ForwardingJudgeDouble(t testing.TB) string {
	t.Helper()
	forwardingJudgeDoubleOnce.Do(func() {
		forwardingJudgeDoublePath, forwardingJudgeDoubleErr = buildTool(t, "forwardingjudgedouble")
	})
	if forwardingJudgeDoubleErr != "" {
		t.Fatalf("build the forwarding judge test double: %s", forwardingJudgeDoubleErr)
	}
	return forwardingJudgeDoublePath
}

// buildTool builds the program tests/<name> into a temporary directory. It returns the path of
// the binary, or an error text.
func buildTool(t testing.TB, name string) (string, string) {
	dir, err := os.MkdirTemp("", "office-"+name+"-")
	if err != nil {
		return "", err.Error()
	}
	p := filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", p, "github.com/mrsimpson/agentic-office/tests/"+name)
	cmd.Dir = moduleRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", err.Error() + "\n" + string(out)
	}
	return p, ""
}

// ForwardingJudgeRequests reads the requests that the forwarding judge test double recorded. A
// missing file has no requests.
func ForwardingJudgeRequests(t testing.TB, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var v map[string]any
		if json.Unmarshal(sc.Bytes(), &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

// ACPRecord is one step that the ACP test double recorded.
type ACPRecord map[string]any

// Kind is the kind of the step: start, initialize, session/new, prompt, prompt_end,
// permission, cancel, mcp_error or exit.
func (r ACPRecord) Kind() string { s, _ := r["kind"].(string); return s }

// Text is the text of a prompt.
func (r ACPRecord) Text() string { s, _ := r["text"].(string); return s }

// ReadACPRecords reads the record file of the ACP test double. A missing file has no records.
func ReadACPRecords(t testing.TB, path string) []ACPRecord {
	t.Helper()
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []ACPRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var r ACPRecord
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			continue // a line in the middle of being written
		}
		out = append(out, r)
	}
	return out
}

// WaitACPRecord waits until a record matches and returns it with all records so far.
func WaitACPRecord(t testing.TB, path string, timeout time.Duration, match func(ACPRecord) bool) (ACPRecord, []ACPRecord) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		recs := ReadACPRecords(t, path)
		for _, r := range recs {
			if match(r) {
				return r, recs
			}
		}
		if time.Now().After(deadline) {
			b, _ := json.MarshalIndent(recs, "", "  ")
			t.Fatalf("the ACP test double did not record the expected step within %s; records:\n%s", timeout, b)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
