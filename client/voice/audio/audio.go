// Package audio is the audio output of the voice (if-audio-out): what the voice hands to the
// speech program of the participant's own device, so that text is spoken aloud.
//
// The text goes to a speech program that runs as the user, like the recorder programs of the
// ears: "say" on macOS, "spd-say" or "espeak-ng" on Linux, or the command speak.command of the
// configuration file (FindEngine). The text reaches a program on its standard input or as one
// argument. It never becomes part of a shell string, so text of another participant cannot run
// a command. The voice that the user chose goes to the program as its voice option, or to a
// command in its environment variable OFFICE_SPEAK_VOICE.
//
// A program that speaks must block until it has finished and stop when it is stopped. Piper and
// Kokoro need a small script around them that reads text from standard input and plays it.
package audio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// Engine is a speech program and what the voice tells the user about it.
type Engine struct {
	// Command is the program and its arguments.
	Command []string
	// Stdin is true if the text goes to the standard input of the program. Otherwise it is
	// the last argument, after "--".
	Stdin bool
	// Env is added to the environment of the program.
	Env []string
	// Label says which program speaks, for the user: "say".
	Label string
}

// engineSpec builds the command of one speech program for a voice. An empty voice is the
// default voice of the system.
type engineSpec struct {
	program string
	stdin   bool
	build   func(voice string) []string
}

// engines are tried in this order when no speech command is configured.
var engines = []engineSpec{
	{"spd-say", false, func(v string) []string { // Speech Dispatcher; -w waits until the text is spoken
		a := []string{"spd-say", "-w"}
		if v != "" {
			a = append(a, "-y", v)
		}
		return a
	}},
	{"espeak-ng", true, func(v string) []string {
		a := []string{"espeak-ng", "--stdin"}
		if v != "" {
			a = append(a, "-v", v)
		}
		return a
	}},
}

func init() {
	if runtime.GOOS == "darwin" {
		// say reads the text from standard input when it gets no text argument.
		engines = append([]engineSpec{{"say", true, func(v string) []string {
			a := []string{"say"}
			if v != "" {
				a = append(a, "-v", v)
			}
			return a
		}}}, engines...)
	}
}

// FindEngine returns the speech program: command if it is not empty (a program and its arguments,
// text on standard input), else the first program of the system that is installed. voice is the
// name of the voice; empty means the default voice of the system. command gets the voice in the
// environment variable OFFICE_SPEAK_VOICE. The command is never run through a shell.
func FindEngine(voice string, command []string) (Engine, error) {
	voice = strings.TrimSpace(voice)
	if len(command) > 0 {
		if _, err := exec.LookPath(command[0]); err != nil {
			return Engine{}, fmt.Errorf("the speech command %q was not found: %w", command[0], err)
		}
		return Engine{Command: command, Stdin: true, Env: []string{"OFFICE_SPEAK_VOICE=" + voice}, Label: command[0]}, nil
	}
	var names []string
	for _, e := range engines {
		if _, err := exec.LookPath(e.program); err != nil {
			names = append(names, e.program)
			continue
		}
		return Engine{Command: e.build(voice), Stdin: e.stdin, Label: e.program}, nil
	}
	return Engine{}, fmt.Errorf("no speech program found (tried %s); install one, or set speak.command "+
		"in your configuration file to a program that reads text from stdin and speaks it", strings.Join(names, ", "))
}

// Speak runs the program with the text and returns when the text is spoken, or when ctx ends: the
// program and its children are then stopped, so the speech ends at once. A stop through ctx is no
// error.
func (e Engine) Speak(ctx context.Context, text string) error {
	if len(e.Command) == 0 {
		return errors.New("no speech program")
	}
	args := append([]string(nil), e.Command[1:]...)
	if !e.Stdin {
		args = append(args, "--", text)
	}
	cmd := exec.CommandContext(ctx, e.Command[0], args...)
	// Own process group: a command with sh -c has children that must stop too.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	if e.Stdin {
		cmd.Stdin = strings.NewReader(text)
	}
	if len(e.Env) > 0 {
		cmd.Env = append(os.Environ(), e.Env...)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%s: %w: %s", e.Label, err, msg)
		}
		return fmt.Errorf("%s: %w", e.Label, err)
	}
	return nil
}
