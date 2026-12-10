package cli

// The settings of a kind of harness (dec-agent-harness-kinds): the file harness/<kind>.yaml in the
// configuration folder of the client. Only the agent launcher writes it; the harness never gets
// that folder, which also holds the key of the user.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
)

// The kinds of harness (agent.harness, --harness).
const (
	HarnessKiro     = "kiro"
	HarnessOpencode = "opencode"
	HarnessClaude   = "claude"
)

// HarnessKinds are the kinds of harness, in the order of the help text.
var HarnessKinds = []string{HarnessKiro, HarnessOpencode, HarnessClaude}

// AgentHarness is the harness of a run: its kind and the settings of its file.
type AgentHarness struct {
	Kind string
	// Command is the program, by name or path. Empty: the usual name of the kind.
	Command string
	// Version is the version that the launcher expects. Empty: any that the runner can run.
	Version string
	// Unset are environment variables that the harness does not get.
	Unset []string
	// Config is the configuration of opencode, as JSON. Empty: none.
	Config string
}

// harnessFile is the form of the file harness/<kind>.yaml.
type harnessFile struct {
	Command string    `yaml:"command"`
	Version string    `yaml:"version"`
	Unset   []string  `yaml:"unset"`
	Config  yaml.Node `yaml:"config"`
}

// harnessFilePath is the settings file of a kind of harness.
func harnessFilePath(kind string) string {
	return filepath.Join(coreapi.ClientConfigDir(), "harness", kind+".yaml")
}

// readHarnessFile reads the settings of the kind. A missing file gives the defaults of the kind. A
// relative path in command is relative to the folder of the file.
func readHarnessFile(kind string) (AgentHarness, error) {
	h := AgentHarness{Kind: kind}
	path := harnessFilePath(kind)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return h, usagef("settings of the harness %s: %v", path, err)
	}
	var f harnessFile
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	// An empty file, or one with comments only, has no settings (io.EOF).
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return h, usagef("settings of the harness %s: %s", path, strings.TrimPrefix(err.Error(), "yaml: "))
	}
	h.Command, h.Version, h.Unset = f.Command, f.Version, f.Unset
	if strings.ContainsRune(h.Command, filepath.Separator) && !filepath.IsAbs(h.Command) {
		h.Command = filepath.Join(filepath.Dir(path), h.Command)
	}
	for _, n := range h.Unset {
		if !envName.MatchString(n) {
			return h, usagef("settings of the harness %s: unset: %q is not the name of an environment variable", path, n)
		}
	}
	if f.Config.Kind != 0 {
		if kind != HarnessOpencode {
			return h, usagef("settings of the harness %s: config is for opencode only", path)
		}
		if f.Config.Kind != yaml.MappingNode {
			return h, usagef("settings of the harness %s: config must be a mapping, the configuration of opencode", path)
		}
		var v any
		if err := f.Config.Decode(&v); err != nil {
			return h, usagef("settings of the harness %s: config: %v", path, err)
		}
		j, err := json.Marshal(v)
		if err != nil {
			return h, usagef("settings of the harness %s: config cannot be JSON: %v", path, err)
		}
		h.Config = string(j)
	}
	return h, nil
}
