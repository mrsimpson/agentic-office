package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
)

// RecordOptions are the options of "office record".
type RecordOptions struct {
	// Ears are the audio source and the models.
	Ears EarsOptions
	// Owner is the display name of the owner; Source and Title go into the conversation.
	Owner, Source, Title string
	// Write receives the conversation after every utterance.
	Write func(*coreapi.Conversation) error
}

// Record is the hook for "office record". Nil means the ears are not built in.
var Record func(ctx context.Context, o RecordOptions, progress func(string)) (*coreapi.Conversation, error)

// cmdRecord records a conversation in the room on this device and writes it in the import format
// (dec-local-recording), for "office session import".
func cmdRecord(e *env, fs *flag.FlagSet) func([]string) error {
	var eo EarsOptions
	mic := fs.Bool("mic", false, "record the microphone (the default)")
	fs.StringVar(&eo.WAV, "wav", "", "transcribe a WAV file instead of the microphone")
	fs.StringVar(&eo.MicDevice, "mic-device", "", "input for --mic (env OFFICE_MIC_DEVICE, default the input of the system)")
	fs.StringVar(&eo.Model, "model", "", "Whisper model: a name of \"office models list\" or a file (env OFFICE_WHISPER_MODEL)")
	fs.BoolVar(&eo.Fast, "fast", false, "use the fast Whisper model small instead of the best one for the language")
	fs.StringVar(&eo.VADModel, "vad-model", "", "Silero VAD model (env OFFICE_VAD_MODEL)")
	fs.StringVar(&eo.Language, "language", "", "spoken language, for example de or en (env OFFICE_WHISPER_LANGUAGE, default de)")
	fs.IntVar(&eo.Threads, "threads", 0, "Whisper threads (env OFFICE_WHISPER_THREADS)")
	fs.DurationVar(&eo.EndSilence, "end-silence", 0, "silence that ends a sentence (env OFFICE_EARS_END_SILENCE, default 500ms)")
	fs.StringVar(&eo.Vocabulary, "vocabulary", "", "file with terms for Whisper, one per line (default .office/vocabulary.txt, if it is there)")
	fs.StringVar(&eo.VoicePrint, "voice-print", "", "voice print file (env OFFICE_VOICE_PRINT, default <data dir>/voiceprint.json)")
	fs.BoolVar(&eo.Debug, "debug", false, "report how each stretch of another voice was assigned to a speaker (env OFFICE_EARS_DEBUG)")
	name := fs.String("name", "", "your name in the conversation (default: your registered name)")
	title := fs.String("title", "", "title of the conversation")
	agreed := fs.Bool("all-agreed", false, "confirm that everyone present agreed to the recording (else the command asks)")
	force := fs.Bool("force", false, "replace the file if it exists")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("usage: office record <conversation.json> [--mic [--mic-device NAME] | --wav FILE] [--name N] [--title T] " +
				"[--all-agreed] [--force] [--language L] [--fast] [--model NAME|FILE] [--vocabulary FILE] [--voice-print FILE] [--debug]")
		}
		out := args[0]
		if *mic && eo.WAV != "" {
			return usagef("use --mic or --wav, not both")
		}
		eo.Mic = eo.WAV == ""
		if Record == nil {
			return errEarsNotImplemented
		}
		if _, err := os.Stat(out); err == nil && !*force {
			return usagef("%s exists; use --force to replace it", out)
		}
		if eo.VoicePrint == "" {
			eo.VoicePrint = voicePrintEnv()
		}
		if ShowVoicePrint != nil {
			if i, err := ShowVoicePrint(eo.VoicePrint); err != nil {
				return err
			} else if !i.Exists {
				return fmt.Errorf("a recording needs your voice print at %s, so that it can tell you from the others: "+
					"run \"office voice enrol\" first", i.File)
			}
		}
		owner := strings.TrimSpace(*name)
		if owner == "" {
			n, err := e.registeredName()
			if err != nil {
				return fmt.Errorf("your name for the conversation: %w; give it with --name", err)
			}
			owner = n
		}
		if !*agreed {
			if !e.canAsk() {
				return usagef("a recording needs the agreement of everyone present: confirm it with --all-agreed")
			}
			fmt.Fprint(e.stderr, "Everyone present must agree to the recording. Did everyone agree? [y/N] ")
			answer, _ := bufio.NewReader(e.stdin).ReadString('\n')
			if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
				return errors.New("not confirmed; nothing was recorded")
			}
		}
		start := time.Now()
		o := RecordOptions{Ears: eo, Owner: owner, Title: *title,
			Source: fmt.Sprintf("Local recording by %s, started %s; %s confirmed that everyone present agreed",
				owner, start.Format(time.RFC3339), owner),
			Write: func(c *coreapi.Conversation) error { return writeConversation(out, c) }}
		conv, err := Record(e.ctx, o, e.progress)
		if err != nil {
			return err
		}
		if len(conv.Utterances) == 0 {
			return fmt.Errorf("nothing was said; %s was not written", out)
		}
		if e.json {
			e.printJSON(map[string]any{"file": out, "participants": len(conv.Participants), "utterances": len(conv.Utterances)})
			return nil
		}
		fmt.Fprintln(e.stdout, out)
		e.progress(fmt.Sprintf("%d utterances of %d speakers in %s. Check the names, then: office session import %s",
			len(conv.Utterances), len(conv.Participants), out, out))
		return nil
	}
}

// registeredName asks the hub for the display name of the key.
func (e *env) registeredName() (string, error) {
	c, err := e.client()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	return c.DisplayName(ctx)
}

// writeConversation writes the conversation to a file that only the user can read, through a
// temporary file, so that the file is always a complete conversation.
func writeConversation(path string, c *coreapi.Conversation) error {
	if len(c.Utterances) == 0 {
		return nil
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".record-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
