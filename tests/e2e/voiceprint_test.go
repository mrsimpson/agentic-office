//go:build e2e

package e2e

// End-to-end tests of the voice print of the ears (dec-voice-print, dec-overlap-hint): the owner
// enrols with "office voice enrol", then joins with loudspeakers: a meeting in which the owner
// speaks close to the microphone and a second voice comes from the loudspeakers. Only the owner's
// sentences may reach the session. The voices are synthetic (see testdata/voiceprint/README.md).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

const (
	enrolWAV   = "testdata/voiceprint/owner-enrol.wav"
	meetingWAV = "testdata/voiceprint/meeting.wav"
)

// ownerWords are key words of the owner's three sentences in meeting.wav, in order. The remote
// voice says "kunden kosten" and "entscheidung datenbank".
var (
	ownerWords  = [][]string{{"release", "woche"}, {"folien", "besprechung"}, {"aufgabe", "freitag"}}
	remoteWords = [][]string{{"kunde", "kosten"}, {"entscheidung", "datenbank"}}
)

func has(text string, words []string) bool {
	l := strings.ToLower(text)
	for _, w := range words {
		if !strings.Contains(l, w) {
			return false
		}
	}
	return true
}

// voicePrintModels returns the environment of a test that enrols a voice print: the VAD model, and
// the speaker model, which is in the model directory ("make models"); the tests never download
// it. Without it the test is skipped. The voice print runs the speaker model on the CPU, so the
// test takes a slot.
func voicePrintModels(t *testing.T) []string {
	t.Helper()
	vad := vadModelFile(t)
	speakerModelFile(t)
	earsSlot(t)
	return []string{vad}
}

// meetingSentences are the sentences of meeting.wav, one for each line of meeting.txt, without
// the name of the voice at the start of the line.
func meetingSentences(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("testdata/voiceprint/meeting.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if _, text, ok := strings.Cut(l, "): "); ok {
				l = text
			}
			out = append(out, l)
		}
	}
	if len(out) != 5 {
		t.Fatalf("meeting.txt has %d sentences, want 5", len(out))
	}
	return out
}

// voiceEnv returns the environment with the models and a voice print file of this test.
func voiceEnv(t *testing.T, env []string) ([]string, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "voiceprint.json")
	return append(env, "OFFICE_VOICE_PRINT="+file), file
}

// TestVoicePrintEnrolShowDelete: the voice print is made from speech, kept readable for the user
// only, described without its numbers, and deleted on request.
func TestVoicePrintEnrolShowDelete(t *testing.T) {
	t.Parallel()
	models := voicePrintModels(t)
	m := newMeeting(t)
	env, file := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))

	out, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV, "--json")
	if code != 0 {
		t.Fatalf("voice enrol: exit %d, %q, %q", code, out, errOut)
	}
	var r struct {
		File    string  `json:"file"`
		Seconds float64 `json:"seconds"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || r.File != file || r.Seconds < 10 {
		t.Fatalf("voice enrol --json: %q (%v)", out, err)
	}
	st, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("the voice print has mode %v, want 0600", st.Mode().Perm())
	}

	// A second enrolment needs --replace: nobody loses a print by accident.
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code == 0 || !strings.Contains(errOut, "--replace") {
		t.Fatalf("a second enrolment must fail and name --replace: exit %d, %q", code, errOut)
	}

	out, _, code = contracttest.Run(t, "office", env, "voice", "show", "--json")
	if code != 0 || !strings.Contains(out, `"exists":true`) || strings.Contains(out, "embedding") {
		t.Fatalf("voice show must say that it exists and must not show the numbers: %d %q", code, out)
	}

	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "delete"); code != 0 {
		t.Fatalf("voice delete: %d %q", code, errOut)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the voice print is still there: %v", err)
	}
	out, _, _ = contracttest.Run(t, "office", env, "voice", "show", "--json")
	if !strings.Contains(out, `"exists":false`) {
		t.Fatalf("voice show after delete: %q", out)
	}
}

// TestVoicePrintRefusesTooLittleSpeech: a short recording makes no voice print.
func TestVoicePrintRefusesTooLittleSpeech(t *testing.T) {
	t.Parallel()
	models := voicePrintModels(t)
	m := newMeeting(t)
	env, file := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))
	_, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", testWAV)
	if code == 0 || !strings.Contains(errOut, "not enough") {
		t.Fatalf("a recording of a few seconds must be refused: exit %d, %q", code, errOut)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a refused enrolment must leave no voice print")
	}
}

// TestVoicePrintLoudspeakers: with a voice print, a second voice from the loudspeakers does not
// reach the session. Without it, it does (the headset constraint).
func TestVoicePrintLoudspeakers(t *testing.T) {
	t.Parallel()
	slow(t)
	models := append(earsModels(t), voicePrintModels(t)...)
	m := newMeeting(t)
	env, _ := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))
	bot := m.joinBot()
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code != 0 {
		t.Fatalf("voice enrol: %d %q", code, errOut)
	}

	e := m.startEars(env, "--wav", meetingWAV)
	e.wait("done", 1, patience)
	if n := len(e.ofType("gate")); n != 0 {
		t.Fatalf("without --debug the ears must not report the gate, got %d reports", n)
	}
	got, _ := bot.waitUtterances(t, "ada", 3, patience)
	e.quit()

	if len(got) != 3 {
		t.Fatalf("want the 3 sentences of the owner, got %d: %v", len(got), texts(got))
	}
	for i, ev := range got {
		u := ev.GetUtteranceFinal()
		if !has(u.GetText(), ownerWords[i]) {
			t.Fatalf("utterance %d: %q is not the owner's sentence %d (key words %v)", i, u.GetText(), i+1, ownerWords[i])
		}
		for _, w := range remoteWords {
			if has(u.GetText(), w) {
				t.Fatalf("utterance %d: %q is a sentence of the loudspeaker voice", i, u.GetText())
			}
		}
		if u.GetOverlap() {
			t.Fatalf("utterance %d: %q has the overlap hint, but nobody spoke at the same time", i, u.GetText())
		}
	}
	if n := len(e.ofType("other-voice")); n < 2 {
		t.Fatalf("the ears must report the 2 sentences of the other voice, got %d", n)
	}
}

// TestNoVoicePrintHearsEverything: --no-voice-print is the headset setup. With loudspeakers, the
// voice of the other person is transcribed too, and the ears say nothing about other voices.
func TestNoVoicePrintHearsEverything(t *testing.T) {
	t.Parallel()
	slow(t)
	// Whatever the gate does, the transcriber is called once for each of the five sentences, so
	// the stand-in for Whisper gives the text of the meeting. The voice print of the test exists
	// and is real; the test checks that the option ignores it.
	sentences := meetingSentences(t)
	models := append(fakeSpeech(t, sentences...), voicePrintModels(t)...)
	m := newMeeting(t)
	env, _ := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))
	bot := m.joinBot()
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code != 0 {
		t.Fatalf("voice enrol: %d %q", code, errOut)
	}
	e := m.startEars(env, "--wav", meetingWAV, "--no-voice-print")
	e.wait("done", 1, patience)
	got, _ := bot.waitUtterances(t, "ada", 5, patience)
	e.quit()
	remote := 0
	for _, ev := range got {
		for _, w := range remoteWords {
			if has(ev.GetUtteranceFinal().GetText(), w) {
				remote++
			}
		}
		if ev.GetUtteranceFinal().GetOverlap() {
			t.Fatalf("%q: without a voice print the ears must not set the overlap hint", ev.GetUtteranceFinal().GetText())
		}
	}
	if remote < 2 {
		t.Fatalf("without a voice print the loudspeaker voice must be transcribed too; got %v", texts(got))
	}
}

// TestVoicePrintOverlapHint: when another voice speaks at the same time as the owner, the ears
// mark the utterance (dec-overlap-hint). The owner's words must not be lost completely, and the
// hint must be in the log of an agent. The sentence of the loudspeaker voice may be partly
// there: that is exactly what the hint is for.
func TestVoicePrintOverlapHint(t *testing.T) {
	t.Parallel()
	slow(t)
	models := append(earsModels(t), voicePrintModels(t)...)
	m := newMeeting(t)
	env, _ := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))
	bot := m.joinBot()
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code != 0 {
		t.Fatalf("voice enrol: %d %q", code, errOut)
	}
	e := m.startEars(env, "--wav", "testdata/voiceprint/overlap.wav", "--debug")
	e.wait("done", 1, patience)
	// --debug reports the measurements of the voice print for each sentence.
	gates := e.ofType("gate")
	if len(gates) == 0 || len(gates[0].Windows) == 0 || len(gates[0].KeptMs) == 0 || gates[0].Threshold == 0 {
		t.Fatalf("--debug must report the windows, the kept stretches and the limits: %+v", gates)
	}
	t.Logf("gate: best %.2f, windows %v, kept %v ms, overlap %v", gates[0].Score, gates[0].Windows, gates[0].KeptMs, gates[0].Overlap)
	got, _ := bot.waitUtterances(t, "ada", 1, patience)
	e.quit()

	if !has(got[0].GetUtteranceFinal().GetText(), []string{"aufgabe"}) {
		t.Fatalf("the owner's words are missing: %v", texts(got))
	}
	for _, ev := range got {
		if !ev.GetUtteranceFinal().GetOverlap() {
			t.Fatalf("%q: another voice spoke at the same time, so the overlap hint must be set", ev.GetUtteranceFinal().GetText())
		}
	}
	var hinted bool
	for _, f := range e.ofType("final") {
		hinted = hinted || f.Overlap
	}
	if !hinted {
		t.Fatal("the ears must report the hint with the final sentence")
	}
}

// TestVoiceDebugShowsEachSentence: "office voice debug" judges every sentence of a recording like
// the ears do and says why a sentence would be dropped. The lines hold no text.
func TestVoiceDebugShowsEachSentence(t *testing.T) {
	t.Parallel()
	models := voicePrintModels(t)
	m := newMeeting(t)
	env, _ := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))

	// Without a voice print there is nothing to judge against.
	if _, errOut, code := contracttest.Run(t, earsBinary(env), env, "voice", "debug", "--wav", meetingWAV); code == 0 || !strings.Contains(errOut, "voice enrol") {
		t.Fatalf("voice debug without a voice print: exit %d, %q", code, errOut)
	}
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code != 0 {
		t.Fatalf("voice enrol: %d %q", code, errOut)
	}

	out, errOut, code := contracttest.Run(t, earsBinary(env), env, "voice", "debug", "--wav", meetingWAV, "--json")
	if code != 0 {
		t.Fatalf("voice debug: exit %d, %q, %q", code, out, errOut)
	}
	var got []struct {
		AtMs, AudioMs, SpeechMs int64
		Score                   float64
		Outcome                 string
		DroppedMs               int64
		KeptMs                  [][2]int64
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("voice debug --json: %q (%v)", out, err)
	}
	// The owner speaks the first, the third and the fifth sentence (meeting.txt).
	want := []string{"transcribed", "dropped by the gate", "transcribed", "dropped by the gate", "transcribed"}
	if len(got) != len(want) {
		t.Fatalf("voice debug found %d sentences, want %d: %q", len(got), len(want), out)
	}
	for i, w := range want {
		g := got[i]
		if g.Outcome != w || g.AudioMs <= 0 || g.SpeechMs <= 0 || (w == "transcribed") != (len(g.KeptMs) > 0) || (w != "transcribed") != (g.DroppedMs > 0) {
			t.Errorf("sentence %d: %+v, want the outcome %q", i, g, w)
		}
	}
	for _, s := range meetingSentences(t) {
		if strings.Contains(out, s) {
			t.Fatalf("voice debug must not show the text of a sentence: %q", out)
		}
	}

	// The text form has one line for each sentence, and the reason for a drop.
	out, _, code = contracttest.Run(t, earsBinary(env), env, "voice", "debug", "--wav", meetingWAV)
	if lines := strings.Split(strings.TrimSpace(out), "\n"); code != 0 || len(lines) != 5 || !strings.Contains(lines[1], "dropped by the gate") {
		t.Fatalf("voice debug: exit %d, %q", code, out)
	}
}

// TestVoicePrintShortSentencesOfOthers: a short sentence has little voice to compare, so the gate
// lets a lower similarity pass for it (dec-voice-print). The other voice must still be dropped at
// every length. The synthetic owner does not score like a real one on short stretches (0.04 to 0.2
// at 1 s, where a real voice scores 0.33 to 0.44), so this test cannot show that the owner is
// kept; that rests on recordings with "office voice debug".
func TestVoicePrintShortSentencesOfOthers(t *testing.T) {
	t.Parallel()
	models := voicePrintModels(t)
	m := newMeeting(t)
	env, _ := voiceEnv(t, append(m.user("ada", "human", m.srv.URL), models...))
	if _, errOut, code := contracttest.Run(t, "office", env, "voice", "enrol", "--wav", enrolWAV); code != 0 {
		t.Fatalf("voice enrol: %d %q", code, errOut)
	}
	// The full recording tells where each sentence starts: the owner speaks the first, the third
	// and the fifth, the other voice the second and the fourth (meeting.txt).
	out, errOut, code := contracttest.Run(t, earsBinary(env), env, "voice", "debug", "--wav", meetingWAV, "--json")
	if code != 0 {
		t.Fatalf("voice debug: exit %d, %q, %q", code, out, errOut)
	}
	var starts []struct{ AtMs int64 }
	if err := json.Unmarshal([]byte(out), &starts); err != nil || len(starts) != 5 {
		t.Fatalf("voice debug --json: %q (%v)", out, err)
	}
	full := readPCM(t, meetingWAV)
	for _, ms := range []int{400, 700, 1000, 1400} {
		var cuts []pcm
		for _, i := range []int{1, 3} {
			from := int(starts[i].AtMs) * full.rate / 1000
			cuts = append(cuts, pcm{rate: full.rate, samples: full.samples[from : from+full.rate*ms/1000]})
		}
		wav := filepath.Join(t.TempDir(), "short.wav")
		join(full.rate, 1400*time.Millisecond, cuts...).writeWAV(t, wav)
		out, errOut, code := contracttest.Run(t, earsBinary(env), env, "voice", "debug", "--wav", wav, "--json")
		if code != 0 {
			t.Fatalf("voice debug at %d ms: exit %d, %q, %q", ms, code, out, errOut)
		}
		var got []struct {
			SpeechMs int64
			Score    float64
			Outcome  string
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("voice debug --json: %q (%v)", out, err)
		}
		for _, g := range got {
			t.Logf("other voice, %d ms: %d ms of speech, best %.2f, %s", ms, g.SpeechMs, g.Score, g.Outcome)
			if g.Outcome == "transcribed" {
				t.Errorf("the other voice passed the gate at %d ms of audio: %+v", ms, g)
			}
		}
	}
}
