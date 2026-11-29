//go:build !fakewhisper

package ears

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/ggerganov/whisper.cpp/bindings/go/pkg/whisper"
)

// transcriber is one whisper.cpp model and context. It is not safe for parallel use.
type transcriber struct {
	model whisper.Model
	ctx   whisper.Context
}

// newTranscriber loads the Whisper model. (The build tag fakewhisper replaces this file by
// whisper_fake.go.)
func newTranscriber(modelPath, lang string, threads int) (speechToText, error) {
	quiet()
	m, err := whisper.New(modelPath)
	if err != nil {
		return nil, err
	}
	c, err := m.NewContext()
	if err != nil {
		m.Close()
		return nil, err
	}
	if err := c.SetLanguage(lang); err != nil {
		m.Close()
		return nil, err
	}
	c.SetThreads(uint(threads))
	// The VAD of the ears already cut the sentence. Whisper's own VAD stays off.
	c.SetVAD(false)
	return &transcriber{model: m, ctx: c}, nil
}

// prepareTranscriber makes sure that the speech model of c is there: a model of the catalogue is
// downloaded once.
func prepareTranscriber(ctx context.Context, c Choice, progress func(string)) error {
	return c.ensure(ctx, progress)
}

// transcribe returns the text of one sentence.
func (t *transcriber) transcribe(samples []float32) (string, error) {
	if err := t.ctx.Process(samples, nil, nil, nil); err != nil {
		return "", err
	}
	var parts []string
	for {
		seg, err := t.ctx.NextSegment()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, strings.TrimSpace(seg.Text))
	}
	return clean(strings.Join(parts, " ")), nil
}

// setPrompt sets Whisper's initial prompt for the next sentences ("" for none).
func (t *transcriber) setPrompt(p string) { t.ctx.SetInitialPrompt(p) }

func (t *transcriber) close() { t.model.Close() }
