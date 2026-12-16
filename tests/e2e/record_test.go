//go:build e2e

package e2e

// End-to-end tests of a local recording (dec-local-recording): "office record" transcribes a
// conversation with two voices on the device, names the owner by the voice print and the other
// voice "Speaker 1", and writes a file that "office session import" takes.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// TestRecordTellsOwnerFromOthers: the owner speaks three sentences, a second voice two from the
// loudspeakers. The file has the owner with the registered name and one other speaker, in the
// order of the audio, with text only, and imports as a session.
func TestRecordTellsOwnerFromOthers(t *testing.T) {
	t.Parallel()
	// The stand-in for Whisper returns the lines in the order of the transcriber calls; the
	// recording transcribes the stretches in the order of the audio, so the lines are meeting.txt.
	sentences := meetingSentences(t)
	models := append(fakeSpeech(t, sentences...), voicePrintModels(t)...)
	m := newMeeting(t)
	env, _ := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code != 0 {
		t.Fatalf("voice enrol: %d %q", code, errOut)
	}
	file := filepath.Join(t.TempDir(), "conversation.json")

	// Without a terminal, the agreement of everyone present must be confirmed with a flag.
	if _, errOut, code := contracttest.Run(t, earsBinary(env), env, "record", file, "--wav", meetingWAV); code != 2 || !strings.Contains(errOut, "--all-agreed") {
		t.Fatalf("record without --all-agreed: exit %d, %q", code, errOut)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a refused recording must write no file")
	}

	out, errOut, code := contracttest.Run(t, earsBinary(env), env, "record", file, "--wav", meetingWAV, "--all-agreed", "--title", "Planning", "--json")
	if code != 0 {
		t.Fatalf("record: exit %d, %q, %q", code, out, errOut)
	}
	st, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("the file has mode %v, want 0600", st.Mode().Perm())
	}
	b, _ := os.ReadFile(file)
	var conv struct {
		Source       string `json:"source"`
		Title        string `json:"title"`
		Participants []struct{ ID, Name, Kind string }
		Utterances   []struct{ Speaker, Text, Time, Modality string }
	}
	if err := json.Unmarshal(b, &conv); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	if conv.Title != "Planning" || !strings.Contains(conv.Source, "agreed") {
		t.Fatalf("title %q, source %q: the source must say that everyone agreed", conv.Title, conv.Source)
	}
	names := map[string]string{}
	for _, p := range conv.Participants {
		names[p.ID] = p.Name
	}
	if len(names) != 2 || names["owner"] != "ada" || names["speaker-1"] != "Speaker 1" {
		t.Fatalf("want the owner ada and Speaker 1, got %+v", conv.Participants)
	}
	want := []string{"owner", "speaker-1", "owner", "speaker-1", "owner"}
	if len(conv.Utterances) != len(want) {
		t.Fatalf("want %d utterances, got %+v", len(want), conv.Utterances)
	}
	for i, u := range conv.Utterances {
		if u.Speaker != want[i] || u.Text != sentences[i] || u.Modality != "voice" || u.Time == "" {
			t.Fatalf("utterance %d: %+v, want speaker %s with %q", i, u, want[i], sentences[i])
		}
	}

	if strings.Contains(errOut, "voices:") {
		t.Fatalf("without --debug the recording must not report the voices: %q", errOut)
	}

	// --debug reports how each stretch of the other voice was assigned: the first one is a new
	// voice, the second one joins it.
	_, errOut, code = contracttest.Run(t, earsBinary(env), env, "record", file, "--wav", meetingWAV, "--all-agreed", "--force", "--debug")
	if code != 0 {
		t.Fatalf("record --debug: exit %d, %q", code, errOut)
	}
	var lines []string
	for _, l := range strings.Split(errOut, "\n") {
		if strings.HasPrefix(l, "voices: ") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 || !strings.Contains(lines[0], "none heard before") || !strings.Contains(lines[0], "new voice, Speaker 1") ||
		!strings.Contains(lines[1], "similarity Speaker 1 0.") || !strings.HasSuffix(lines[1], ": Speaker 1") {
		t.Fatalf("--debug must report both stretches of the other voice and their assignment: %q", lines)
	}

	// The file is in the import format.
	if _, errOut, code := contracttest.Run(t, "office", env, "session", "import", file); code != 0 {
		t.Fatalf("session import: exit %d, %q", code, errOut)
	}
}

// TestRecordNeedsVoicePrint: without a voice print, the recording does not start.
func TestRecordNeedsVoicePrint(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	env, _ := voiceEnv(t, m.user("ada", "human", m.srv.URL))
	file := filepath.Join(t.TempDir(), "conversation.json")
	_, errOut, code := contracttest.Run(t, "office", env, "record", file, "--wav", meetingWAV, "--all-agreed")
	if code == 0 || !strings.Contains(errOut, "voice enrol") {
		t.Fatalf("record without a voice print: exit %d, %q", code, errOut)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a refused recording must write no file")
	}
}
