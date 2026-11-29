//go:build e2e

package e2e

// The stand-in for Whisper (the program office-fakewhisper, built with a tag that the default
// build never sees) is a test tool, so it is tested like one: it gives the lines of a text file,
// it refuses to start without the file, and the normal office does not know the variable.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// The ears with the stand-in send the lines of the text file, in order, one for each sentence of
// the WAV, and nothing else: the speech of the WAV (the German test sentences) does not matter.
func TestFakeWhisperGivesTheLinesOfTheFile(t *testing.T) {
	t.Parallel()
	slow(t) // the WAV plays in real time
	lines := []string{"Erster Satz aus der Datei.", "Zweiter Satz aus der Datei.", "Dritter Satz aus der Datei."}
	m := newMeeting(t)
	ada := append(m.user("ada", "human", m.srv.URL), fakeEnv(t, lines...)...)
	bot := m.joinBot()

	e := m.startEars(ada, "--wav", testWAV)
	e.wait("done", 1, patience)
	got, _ := bot.waitUtterances(t, "ada", len(lines), patience)
	e.quit()
	if len(got) != len(lines) {
		t.Fatalf("want %d utterances, got %d", len(lines), len(got))
	}
	for i, ev := range got {
		if text := ev.GetUtteranceFinal().GetText(); text != lines[i] {
			t.Errorf("utterance %d is %q, want %q", i+1, text, lines[i])
		}
	}
	if n := len(e.ofType("final")); n != len(lines) {
		t.Errorf("the ears report %d final sentences, want %d", n, len(lines))
	}
}

// Without the text file, the program with the stand-in does not start, and says why: a test can
// not run by mistake without a text.
func TestFakeWhisperNeedsTheFile(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	env := append(m.user("ada", "human", m.srv.URL), vadModelFile(t))
	_, errOut, code := contracttest.Run(t, "office-fakewhisper", env, "meeting", "join", m.sid, "--wav", testWAV)
	if code == 0 || !strings.Contains(errOut, fakeTranscriptEnv) {
		t.Fatalf("join without a transcript file: exit %d, %q", code, errOut)
	}
	missing := filepath.Join(t.TempDir(), "missing.txt")
	_, errOut, code = contracttest.Run(t, "office-fakewhisper", append(env, fakeTranscriptEnv+"="+missing), "meeting", "join", m.sid, "--wav", testWAV)
	if code == 0 || !strings.Contains(errOut, "missing.txt") {
		t.Fatalf("join with a transcript file that is not there: exit %d, %q", code, errOut)
	}
}

// The normal office does not know the variable: with a text file and no Whisper model, it fails
// with the model error, as before.
func TestOfficeIgnoresTheFakeTranscript(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	file := filepath.Join(t.TempDir(), "transcript.txt")
	writeFile(t, file, "Ein Satz.\n")
	absent := filepath.Join(t.TempDir(), "no-such-model.bin")
	env := append(m.user("ada", "human", m.srv.URL), vadModelFile(t), fakeTranscriptEnv+"="+file, "OFFICE_WHISPER_MODEL="+absent)
	_, errOut, code := contracttest.Run(t, "office", env, "meeting", "join", m.sid, "--wav", testWAV, "--no-voice-print")
	if code == 0 || !strings.Contains(errOut, "no-such-model.bin not found") {
		t.Fatalf("join with a missing Whisper model: exit %d, %q", code, errOut)
	}
}
