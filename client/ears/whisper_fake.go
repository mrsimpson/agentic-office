//go:build fakewhisper

package ears

// This file replaces whisper.go in the build with the tag fakewhisper. That build is only for the
// end-to-end tests: Whisper is the slowest part of the ears, and most tests only need sentences
// that arrive in order. The voice activity detection, the voice print and the whole pipeline
// around Whisper stay the real ones. The default build has no such hook.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// fakeTranscriptEnv names a text file with one sentence per line. The n-th call of transcribe
// returns the n-th line.
const fakeTranscriptEnv = "OFFICE_FAKE_TRANSCRIPT"

// fakeLines reads the sentences of the transcript file. It fails without the variable, so that a
// test cannot run by mistake without a text.
func fakeLines() ([]string, error) {
	path := os.Getenv(fakeTranscriptEnv)
	if path == "" {
		return nil, fmt.Errorf("this build of office has no Whisper: it returns the sentences of a text file; "+
			"set %s to a file with one sentence per line", fakeTranscriptEnv)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fakeTranscriptEnv, err)
	}
	var lines []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return nil, errors.New(fakeTranscriptEnv + ": the file " + path + " has no sentence")
	}
	return lines, nil
}

// fakeTranscriber returns the lines of the transcript file, one for each call, and "" when they
// are used up. It does not wait.
type fakeTranscriber struct {
	lines  []string
	next   int
	prompt string
}

func newTranscriber(modelPath, lang string, threads int) (speechToText, error) {
	lines, err := fakeLines()
	if err != nil {
		return nil, err
	}
	return &fakeTranscriber{lines: lines}, nil
}

// prepareTranscriber checks the transcript file instead of the Whisper model, which this build
// does not need and does not download.
func prepareTranscriber(ctx context.Context, c Choice, progress func(string)) error {
	_, err := fakeLines()
	return err
}

func (t *fakeTranscriber) transcribe(samples []float32) (string, error) {
	if t.next >= len(t.lines) {
		return "", nil
	}
	text := clean(t.lines[t.next])
	t.next++
	return text, nil
}

func (t *fakeTranscriber) setPrompt(p string) { t.prompt = p }

func (t *fakeTranscriber) close() {}
