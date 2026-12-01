package cli

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// copyToClipboard puts text into the clipboard of the desktop with the clipboard program of the
// platform: pbcopy on macOS, else wl-copy on Wayland, xclip or xsel. It fails when none of them
// takes the text, for example through SSH.
func copyToClipboard(text string) error {
	var programs [][]string
	if runtime.GOOS == "darwin" {
		programs = [][]string{{"pbcopy"}}
	} else {
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			programs = append(programs, []string{"wl-copy"})
		}
		programs = append(programs, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "--clipboard", "--input"})
	}
	for _, p := range programs {
		path, err := exec.LookPath(p[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(path, p[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if cmd.Run() == nil {
			return nil
		}
	}
	return errors.New("no clipboard program took the text")
}
