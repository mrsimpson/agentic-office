package coreapi

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"syscall"
)

// Environment variables that ConfigFromEnv reads.
const (
	EnvHub        = "OFFICE_HUB"
	EnvCACert     = "OFFICE_CA_CERT"
	EnvKey        = "OFFICE_KEY"
	EnvTokenFile  = "OFFICE_TOKEN_FILE"
	EnvRuntimeDir = "OFFICE_RUNTIME_DIR"
	// EnvNoConfigFiles tells "office mcp" to take the connection from the environment alone and to
	// read no configuration file. The runner sets it for the MCP server of the harness: the server
	// gets everything it needs in its environment, and the harness has no right to read the files
	// (the user file lies next to the key of the user, and the project file may be one that the
	// harness must not even read, see dec-agent-sandbox).
	EnvNoConfigFiles = "OFFICE_NO_CONFIG_FILES"
	EnvTenant        = "OFFICE_TENANT"
)

// DefaultHub is the hub URL if OFFICE_HUB is not set.
const DefaultHub = "https://127.0.0.1:8740"

// Config tells a client where the server is and where its local files live.
type Config struct {
	// Hub is the base URL of the office hub, for example "https://127.0.0.1:8740".
	Hub string
	// CACert is a PEM file with the certificate of the server (its tls.crt if it is
	// self-signed). Empty means: trust the system roots only.
	CACert string
	// Tenant is the tenant the client works in. The calls of the meeting, the records, the tasks
	// and the slides name it. The calls of the auth API, the user API and the tenant API do not.
	Tenant string
	// KeyFile is the private key of this actor.
	KeyFile string
	// RuntimeDir is the private directory for local logs and state.
	RuntimeDir string
	// TeamAgent is the ID of the team agent that this client works as (dec-team-agents), or empty.
	// The client then authenticates with KeyFile, which is the key of the agent launcher, and asks
	// for a token as the agent. DefinitionVersion is the version of the definition that the agent
	// launcher confirmed.
	TeamAgent         string
	DefinitionVersion string
	// TokenFile is a file with the token of an agent that another process keeps fresh. With it, the
	// client has no key: a harness gets the token of its team agent this way and never the key of
	// the agent launcher. KeyFile is empty then.
	TokenFile string
}

// ConfigFromEnv returns the configuration from the OFFICE_* environment variables and the
// defaults:
//
//   - Hub: OFFICE_HUB, else DefaultHub.
//   - CACert: OFFICE_CA_CERT, else <config dir>/agentic-office/client/hub.crt if it exists,
//     else empty (system roots).
//   - Tenant: OFFICE_TENANT, else empty. A client without a tenant can only call the auth API, the
//     user API and the tenant API.
//   - KeyFile: OFFICE_KEY, else <config dir>/agentic-office/client/key.pem.
//   - RuntimeDir: OFFICE_RUNTIME_DIR, else $XDG_RUNTIME_DIR/agentic-office, else
//     <temp dir>/agentic-office-<uid>.
func ConfigFromEnv() Config {
	c := Config{Hub: os.Getenv(EnvHub), CACert: os.Getenv(EnvCACert), KeyFile: os.Getenv(EnvKey),
		RuntimeDir: os.Getenv(EnvRuntimeDir), Tenant: os.Getenv(EnvTenant), TokenFile: os.Getenv(EnvTokenFile)}
	if c.Hub == "" {
		c.Hub = DefaultHub
	}
	if c.CACert == "" {
		c.CACert = DefaultCACert()
	}
	if c.KeyFile == "" && c.TokenFile == "" {
		c.KeyFile = DefaultKeyFile()
	}
	if c.RuntimeDir == "" {
		if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
			c.RuntimeDir = filepath.Join(d, "agentic-office")
		} else {
			c.RuntimeDir = filepath.Join(os.TempDir(), "agentic-office-"+strconv.Itoa(os.Getuid()))
		}
	}
	return c
}

// Env returns the configuration as OFFICE_* environment variables, for a child process.
func (c Config) Env() []string {
	env := []string{EnvHub + "=" + c.Hub, EnvCACert + "=" + c.CACert,
		EnvRuntimeDir + "=" + c.RuntimeDir, EnvTenant + "=" + c.Tenant}
	if c.TokenFile != "" {
		return append(env, EnvTokenFile+"="+c.TokenFile)
	}
	return append(env, EnvKey+"="+c.KeyFile)
}

// ClientConfigDir is the configuration folder of the client: <config dir>/agentic-office/client.
// <config dir> is $XDG_CONFIG_HOME on every system if it is set to an absolute path. Otherwise it
// is the configuration folder of the system: ~/.config on Linux and ~/Library/Application Support
// on macOS. The folder holds the key, the hub certificate and the user configuration file.
func ClientConfigDir() string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(d) {
		var err error
		if d, err = os.UserConfigDir(); err != nil {
			d = "."
		}
	}
	return filepath.Join(d, "agentic-office", "client")
}

// DefaultCACert is <config dir>/agentic-office/client/hub.crt if that file exists, else "" (the
// system roots).
func DefaultCACert() string {
	if p := filepath.Join(ClientConfigDir(), "hub.crt"); fileExists(p) {
		return p
	}
	return ""
}

// DefaultKeyFile is <config dir>/agentic-office/client/key.pem.
func DefaultKeyFile() string { return filepath.Join(ClientConfigDir(), "key.pem") }

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

var safeName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,127}$`)

// FileName turns a session or participant ID into a file name. Safe IDs (letters, digits, ".",
// "_" and "-", not starting with ".") stay as they are. Other IDs become "=" followed by the
// unpadded base64url form of the ID, so they can never leave the directory.
func FileName(id string) string {
	if safeName.MatchString(id) {
		return id
	}
	return "=" + base64.RawURLEncoding.EncodeToString([]byte(id))
}

// Paths are the local files of one participant in one session.
type Paths struct {
	// Dir is the directory of the session.
	Dir string
	// Log is the local session log (if-local-log).
	Log string
	// Join holds the join state (session ID and join command ID).
	Join string
	// PID holds the process ID of the running replicator.
	PID string
	// ReplicatorLog is the output of a detached replicator.
	ReplicatorLog string
}

// Paths returns the local files of participantID in sessionID and creates the directories
// with mode 0700. It fails if the runtime directory belongs to another user.
func (c Config) Paths(sessionID, participantID string) (Paths, error) {
	if sessionID == "" || participantID == "" {
		return Paths{}, errors.New("session and participant are required")
	}
	if err := privateDir(c.RuntimeDir); err != nil {
		return Paths{}, err
	}
	dir := filepath.Join(c.RuntimeDir, FileName(sessionID))
	if err := privateDir(dir); err != nil {
		return Paths{}, err
	}
	base := filepath.Join(dir, FileName(participantID))
	return Paths{Dir: dir, Log: base + ".jsonl", Join: base + ".join", PID: base + ".pid",
		ReplicatorLog: base + ".replicator.log"}, nil
}

// privateDir creates dir with mode 0700 and checks that it belongs to this user and that
// nobody else can read it.
func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s belongs to another user; set %s", dir, EnvRuntimeDir)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return os.Chmod(dir, 0o700)
	}
	return nil
}
