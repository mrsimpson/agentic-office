//go:build e2e

package e2e

// End-to-end test of the voice (bb-voice) together with the ears (bb-ears): while the voice speaks,
// the ears do not capture, and the stage sees no pause. The microphone and the speech program are
// mocks. The test needs the VAD model and is skipped without it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
)

// TestVoiceMutesTheEars: an agent speaks, and the recorder of the ears is stopped for as long as
// the speech program runs. The recorder is started again afterwards, and no participant.paused
// event reaches the log.
func TestVoiceMutesTheEars(t *testing.T) {
	t.Parallel()
	models := fakeSpeech(t, "unused")
	m := newMeeting(t)
	dir := t.TempDir()
	pidFile, spoken := filepath.Join(dir, "recorder.pid"), filepath.Join(dir, "spoken.txt")
	// The recorder delivers silence like a microphone and records its process ID.
	mic := `echo $$ > '` + pidFile + `'; while :; do head -c 640 /dev/zero; sleep 0.02; done`
	// The speech program waits until the recorder is gone and says whether it was.
	speech := `IFS= read -r line; i=0; while kill -0 "$(cat '` + pidFile + `')" 2>/dev/null && [ $i -lt 100 ]; do i=$((i+1)); sleep 0.1; done; ` +
		`if kill -0 "$(cat '` + pidFile + `')" 2>/dev/null; then echo "mic-alive $line"; else echo "mic-off $line"; fi >> '` + spoken + `'`
	ada := append(m.user("ada", "human", m.srv.URL), models...)
	cfg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cfg, "agentic-office", "client"), 0o755); err != nil {
		t.Fatal(err)
	}
	conf, _ := json.Marshal(map[string]any{"speak": map[string]any{"command": []string{"sh", "-c", speech}}})
	if err := os.WriteFile(filepath.Join(cfg, "agentic-office", "client", "config.yaml"), conf, 0o600); err != nil {
		t.Fatal(err)
	}
	ada = append(ada, "OFFICE_MIC_COMMAND="+mic, "XDG_CONFIG_HOME="+cfg)
	bot := m.joinBot()

	e := m.startEars(ada, "--mic", "--speak")
	e.wait("listening", 1, patience)
	waitCond(t, "the recorder runs", func() bool { return recorderAlive(pidFile) })
	first := recorderPID(t, pidFile)

	botEnv := m.user("bot2", "agent", m.srv.URL)
	m.office(botEnv, "meeting", "join", m.sid)
	m.office(botEnv, "say", "hello from the agent", "--session", m.sid)

	waitCond(t, "the speech", func() bool {
		b, _ := os.ReadFile(spoken)
		return strings.Contains(string(b), "hello from the agent")
	})
	b, _ := os.ReadFile(spoken)
	if got := strings.TrimSpace(string(b)); got != "mic-off hello from the agent" {
		t.Fatalf("the recorder ran while the voice spoke: %q", got)
	}
	// After the speech, the ears listen again with a new recorder.
	waitCond(t, "the recorder starts again", func() bool { return recorderAlive(pidFile) && recorderPID(t, pidFile) != first })

	e.quit()
	evs, _ := bot.events()
	for _, ev := range evs {
		if ev.GetType() == events.ParticipantPaused {
			t.Fatalf("the mute of the ears must not show as a pause: %v", ev)
		}
	}
}

func recorderPID(t *testing.T, file string) int {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

func recorderAlive(file string) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return err == nil && n > 0 && syscall.Kill(n, 0) == nil
}
