package ears

import (
	"strings"
	"unicode"
)

// speechToText turns one sentence of audio into text. The ears use Whisper (whisper.go). It is not
// safe for parallel use.
type speechToText interface {
	// transcribe returns the text of one sentence.
	transcribe(samples []float32) (string, error)
	// setPrompt sets the initial prompt for the next sentences ("" for none).
	setPrompt(p string)
	close()
}

// clean removes what Whisper writes for non-speech: annotations in brackets such as "[Musik]"
// or "(Lachen)", and text without any letter or digit. It returns "" if nothing is left.
func clean(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '[', '(', '*':
			if r == '*' && depth > 0 {
				depth--
				continue
			}
			depth++
			continue
		case ']', ')':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth == 0 {
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if strings.IndexFunc(out, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
		return ""
	}
	return out
}
