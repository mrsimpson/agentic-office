// Package contracttest is the harness for black-box contract tests (dec-contract-tests).
//
// A contract test starts a building block as a real process (or a fake that follows the same
// contract) and talks to it only through its provided interfaces. It must not import the
// packages that implement the block.
//
// StartHub starts a real office-hub with TLS (a self-signed certificate in a temporary data
// directory), an admin key and a signing key file that the harness creates. Server.Participant registers a key for a test participant and
// returns an Actor with authenticated clients; Server.Anonymous returns clients without a token.
//
// Binaries are taken from $OFFICE_BIN_DIR (set by the Makefile). If it is not set, the harness
// builds them once per test binary with "go build".
package contracttest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	archivev1connect "github.com/mrsimpson/agentic-office/hub/archive/api/archivev1connect"
	changesv1connect "github.com/mrsimpson/agentic-office/hub/archive/changes/api/changesv1connect"
	documentv1connect "github.com/mrsimpson/agentic-office/hub/documents/api/documentv1connect"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	identityv1connect "github.com/mrsimpson/agentic-office/hub/identity/api/identityv1connect"
	userv1 "github.com/mrsimpson/agentic-office/hub/identity/userapi"
	"github.com/mrsimpson/agentic-office/hub/identity/userapi/userv1connect"
	decisionv1connect "github.com/mrsimpson/agentic-office/hub/records/decision/api/decisionv1connect"
	"github.com/mrsimpson/agentic-office/hub/records/ingest/api/ingestv1connect"
	minutesv1connect "github.com/mrsimpson/agentic-office/hub/records/minutes/api/minutesv1connect"
	notev1connect "github.com/mrsimpson/agentic-office/hub/records/note/api/notev1connect"
	"github.com/mrsimpson/agentic-office/hub/session/activityapi/sessionactivityv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/commandsapi/sessioncommandsv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/guestapi/guestcommandsv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/importapi/sessionimportv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/listapi/sessionlistv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/sessionstreamv1connect"
	"github.com/mrsimpson/agentic-office/hub/slides/api/slidesv1connect"
	taskv1connect "github.com/mrsimpson/agentic-office/hub/tasks/api/taskv1connect"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
	"github.com/mrsimpson/agentic-office/hub/tenant/api/tenantv1connect"
	"github.com/mrsimpson/agentic-office/hub/wiki/api/wikiv1connect"
)

var (
	buildMu  sync.Mutex
	built    = map[string]string{}
	buildDir string
)

// Binary returns the path of a command from cmd/, for example "office-hub".
func Binary(t testing.TB, name string) string {
	t.Helper()
	if dir := os.Getenv("OFFICE_BIN_DIR"); dir != "" {
		p, err := filepath.Abs(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("binary %s not found in OFFICE_BIN_DIR: %v (run make build)", name, err)
		}
		return p
	}
	buildMu.Lock()
	defer buildMu.Unlock()
	if p, ok := built[name]; ok {
		return p
	}
	if buildDir == "" {
		d, err := os.MkdirTemp("", "office-contracttest-")
		if err != nil {
			t.Fatal(err)
		}
		buildDir = d
	}
	root := moduleRoot(t)
	p := filepath.Join(buildDir, name)
	cmd := exec.Command("go", "build", "-o", p, "./cmd/"+name)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", name, err, out)
	}
	built[name] = p
	return p
}

func moduleRoot(t testing.TB) string {
	out, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}

// Process is a running building block.
type Process struct {
	Cmd    *exec.Cmd
	Stdout *bufio.Reader
	// Stdin is the standard input of the process, for example to send keys.
	Stdin io.WriteCloser

	mu     sync.Mutex
	stderr bytes.Buffer
	done   chan struct{}
}

// Start runs a binary from cmd/ with extra environment variables. The process is killed when
// the test ends.
func Start(t testing.TB, name string, env []string, args ...string) *Process {
	t.Helper()
	return StartIn(t, "", name, env, args...)
}

// StartIn is Start in the working directory dir ("" for the directory of the test).
func StartIn(t testing.TB, dir, name string, env []string, args ...string) *Process {
	t.Helper()
	cmd := exec.Command(Binary(t, name), args...)
	cmd.Env = append(Environ(), env...)
	setDir(cmd, dir)
	// An own pipe for stdout, not StdoutPipe: Wait closes the pipes it created, and output that
	// the test has not read yet would be lost when the process exits.
	stdout, stdoutW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = stdoutW
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	err = cmd.Start()
	stdoutW.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stdout.Close() })
	p := &Process{Cmd: cmd, Stdout: bufio.NewReader(stdout), Stdin: stdin, done: make(chan struct{})}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := stderr.Read(buf)
			p.mu.Lock()
			p.stderr.Write(buf[:n])
			p.mu.Unlock()
			if err != nil {
				break
			}
		}
		_ = cmd.Wait()
		close(p.done)
	}()
	t.Cleanup(func() {
		p.Kill()
		if t.Failed() {
			t.Logf("stderr of %s:\n%s", name, p.Stderr())
		}
	})
	return p
}

// Stderr returns everything the process wrote to stderr so far.
func (p *Process) Stderr() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stderr.String()
}

// Done is closed when the process has exited.
func (p *Process) Done() <-chan struct{} { return p.done }

// Kill stops the process with SIGKILL and waits for it.
func (p *Process) Kill() {
	_ = p.Cmd.Process.Signal(syscall.SIGKILL)
	<-p.done
}

// Stop sends SIGTERM and waits up to timeout. It returns the exit code, or an error on timeout.
func (p *Process) Stop(timeout time.Duration) (int, error) {
	_ = p.Cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return p.Cmd.ProcessState.ExitCode(), nil
	case <-time.After(timeout):
		return -1, errors.New("process did not stop in time")
	}
}

// WaitStderr waits until stderr matches re and returns the first submatch (or the match).
func (p *Process) WaitStderr(t testing.TB, re *regexp.Regexp, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if m := re.FindStringSubmatch(p.Stderr()); m != nil {
			return m[len(m)-1]
		}
		select {
		case <-p.done:
			t.Fatalf("process exited before %q appeared:\n%s", re, p.Stderr())
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatalf("timeout waiting for %q:\n%s", re, p.Stderr())
	return ""
}

var listening = regexp.MustCompile(`listening on (https://\S+)`)

// AdminID is the user ID of the first system admin that StartHub names.
const AdminID = "admin"

// DefaultTenant is the tenant that Participant and EnsureMember use. The first participant becomes
// its tenant admin, the others members. A test that manages tenants itself uses User instead.
const DefaultTenant = "acme"

// Hub is a running office-hub with TLS and a first system admin.
type Hub struct {
	*Process
	URL string
	// DataDir is the data directory of the server.
	DataDir string
	// CertFile is the self-signed TLS certificate of the server. Clients trust it.
	CertFile string
	// AdminKey is the private key of the first system admin (user AdminID).
	AdminKey ed25519.PrivateKey
	// SigningKeyFile is the signing key file that the hub gets with -signing-key.
	SigningKeyFile string
}

// SigningKeyFile returns the signing key file of a hub with the data directory dir. StartHub
// creates it there; the hub itself does not know this name and gets it with -signing-key.
func SigningKeyFile(dir string) string { return filepath.Join(dir, "test-signing.key") }

// StartHub starts office-hub on a free port and waits until it listens. It creates a data
// directory with a key for the first system admin (AdminID) and a signing key file (SigningKeyFile). args are extra flags, for example "-token-ttl", "2s".
func StartHub(t testing.TB, env []string, args ...string) *Hub {
	t.Helper()
	dir := t.TempDir()
	key, err := auth.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	signing, err := auth.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.WriteKey(SigningKeyFile(dir), signing); err != nil {
		t.Fatal(err)
	}
	return StartHubIn(t, dir, key, env, args...)
}

// StartHubIn starts office-hub with an existing data directory, for example to restart a
// server. adminKey is the key of the first system admin AdminID, who was named at the first start. The hub gets the signing key
// file of dir (SigningKeyFile), so a restart signs with the same key.
func StartHubIn(t testing.TB, dir string, adminKey ed25519.PrivateKey, env []string, args ...string) *Hub {
	t.Helper()
	p := Start(t, "office-hub", env, append([]string{"-addr", "127.0.0.1:0", "-data-dir", dir,
		"-signing-key", SigningKeyFile(dir),
		"-first-system-admin", AdminID + "=" + auth.FormatPublicKey(auth.PublicKey(adminKey))}, args...)...)
	// Stop the hub gracefully first, so it ends its last write to the archive before the data
	// directory is removed. Start's cleanup kills it if it does not stop in time.
	t.Cleanup(func() { _, _ = p.Stop(10 * time.Second) })
	return &Hub{Process: p, URL: p.WaitStderr(t, listening, setupTimeout), DataDir: dir,
		CertFile: filepath.Join(dir, "tls.crt"), AdminKey: adminKey, SigningKeyFile: SigningKeyFile(dir)}
}

// HTTPClient returns an HTTP client that trusts the certificate of the server.
func (s *Hub) HTTPClient(t testing.TB) *http.Client {
	t.Helper()
	hc, err := auth.HTTPClient(s.CertFile)
	if err != nil {
		t.Fatal(err)
	}
	return hc
}

// Anonymous returns clients without a token.
func (s *Hub) Anonymous(t testing.TB) Clients {
	return NewClients(s.URL, s.HTTPClient(t))
}

// AsGuest returns clients that send a guest token and name no tenant: a guest belongs to none.
func (s *Hub) AsGuest(t testing.TB, token string) Clients {
	return NewClients(s.URL, s.HTTPClient(t), auth.StaticToken(token))
}

// WithToken returns clients that send a fixed token, for example the token of a stage link, and
// name DefaultTenant (a stage link token has its own tenant and ignores the header).
func (s *Hub) WithToken(t testing.TB, token string) Clients {
	return NewClients(s.URL, s.HTTPClient(t), auth.StaticToken(token), auth.Tenant(DefaultTenant))
}

// Actor is a participant with its own key and authenticated clients.
type Actor struct {
	Clients
	ParticipantID string
	// TenantID is the tenant the calls of the actor name (auth.TenantHeader); empty for none.
	TenantID string
	Key      ed25519.PrivateKey
	KeyID    string
	Tokens   *auth.TokenSource
}

// setupTimeout bounds one setup call of a test (authenticate, register a key, create a tenant). It
// only matters when a call hangs. It is generous because the end-to-end tests run side by side:
// creating a tenant starts Git for its repositories, and many hubs, Git processes and Whisper
// threads share the CPUs.
const setupTimeout = time.Minute

// WithKey returns an actor that authenticates with key and works in DefaultTenant. The key must be
// registered. The actor of a system admin has to use WithTenant with no tenant: a system admin is
// no member of a tenant.
func (s *Hub) WithKey(t testing.TB, key ed25519.PrivateKey) *Actor {
	t.Helper()
	return s.WithTenant(t, key, DefaultTenant)
}

// WithTenant is WithKey for another tenant, or for none ("").
func (s *Hub) WithTenant(t testing.TB, key ed25519.PrivateKey, tenant string) *Actor {
	t.Helper()
	hc := s.HTTPClient(t)
	ts := auth.NewTokenSource(NewClients(s.URL, hc).Identity, key)
	a := &Actor{Clients: NewClients(s.URL, hc, auth.Bearer(ts), auth.Tenant(tenant)), TenantID: tenant, Key: key,
		KeyID: auth.KeyID(auth.PublicKey(key)), Tokens: ts}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	pid, err := ts.ParticipantID(ctx)
	if err != nil {
		t.Fatalf("authenticate key %s: %v", a.KeyID, err)
	}
	a.ParticipantID = pid
	return a
}

// Admin returns the actor of the first system admin. It names no tenant.
func (s *Hub) Admin(t testing.TB) *Actor { return s.WithTenant(t, s.AdminKey, "") }

// RegisterKey registers key for a participant as the system admin and returns the key ID. A new
// user is created; a known user gets the key as a further key.
func (s *Hub) RegisterKey(t testing.TB, participantID, displayName string, kind identityv1.ActorKind, key ed25519.PrivateKey) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	admin := s.Admin(t)
	if displayName == "" {
		// A further key of a known user.
		added, err := admin.User.AddKey(ctx, &userv1.AddKeyRequest{CommandId: coreapi.NewCommandID(),
			UserId: participantID, PublicKey: auth.PublicKey(key)})
		if err != nil {
			t.Fatalf("add a key to %s: %v", participantID, err)
		}
		return added.GetKeyId()
	}
	res, err := admin.User.CreateUser(ctx, &userv1.CreateUserRequest{CommandId: coreapi.NewCommandID(),
		UserId: participantID, DisplayName: displayName, Kind: kind, PublicKey: auth.PublicKey(key)})
	if connect.CodeOf(err) == connect.CodeAlreadyExists {
		added, err := admin.User.AddKey(ctx, &userv1.AddKeyRequest{CommandId: coreapi.NewCommandID(),
			UserId: participantID, PublicKey: auth.PublicKey(key)})
		if err != nil {
			t.Fatalf("add a key to %s: %v", participantID, err)
		}
		return added.GetKeyId()
	}
	if err != nil {
		t.Fatalf("create user %s: %v", participantID, err)
	}
	return res.GetKeyId()
}

// User registers a new key for a user, as a system admin, and returns the authenticated actor. The
// user is created if it is new; User can be called several times for one user (several keys). The
// user is in no tenant and the actor names none.
func (s *Hub) User(t testing.TB, userID, displayName string, kind identityv1.ActorKind) *Actor {
	t.Helper()
	key, err := auth.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s.RegisterKey(t, userID, displayName, kind, key)
	return s.WithTenant(t, key, "")
}

// Participant is User and EnsureMember: the user works in DefaultTenant.
func (s *Hub) Participant(t testing.TB, userID, displayName string, kind identityv1.ActorKind) *Actor {
	t.Helper()
	key, err := auth.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	s.RegisterKey(t, userID, displayName, kind, key)
	s.EnsureMember(t, userID)
	return s.WithKey(t, key)
}

// EnsureMember makes a registered user a member of DefaultTenant. The tenant is created, with the
// user as its tenant admin, if it does not exist yet.
func (s *Hub) EnsureMember(t testing.TB, userID string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	admin := s.Admin(t)
	_, err := admin.Tenant.CreateTenant(ctx, &tenantv1.CreateTenantRequest{CommandId: coreapi.NewCommandID(),
		TenantId: DefaultTenant, DisplayName: "Acme", FirstAdminUserId: userID})
	if connect.CodeOf(err) == connect.CodeAlreadyExists {
		// The tenant exists: add the user unless it is a member already (do not change its role).
		var ms *userv1.ListMembershipsResponse
		if ms, err = admin.User.ListMemberships(ctx, &userv1.ListMembershipsRequest{TenantId: DefaultTenant}); err == nil {
			for _, m := range ms.GetMemberships() {
				if m.GetUserId() == userID && m.GetValidUntil() == nil {
					return
				}
			}
			_, err = admin.User.SetMembership(ctx, &userv1.SetMembershipRequest{CommandId: coreapi.NewCommandID(),
				TenantId: DefaultTenant, UserId: userID, Role: userv1.Role_ROLE_MEMBER})
		}
	}
	if err != nil {
		t.Fatalf("make %s a member of %s: %v", userID, DefaultTenant, err)
	}
}

// Clients holds a Connect client for every office interface.
type Clients struct {
	Commands sessioncommandsv1connect.SessionCommandsServiceClient
	Guest    guestcommandsv1connect.GuestCommandsServiceClient
	Stream   sessionstreamv1connect.SessionStreamServiceClient
	Import   sessionimportv1connect.SessionImportServiceClient
	Activity sessionactivityv1connect.SessionActivityServiceClient
	Sessions sessionlistv1connect.SessionListServiceClient
	Identity identityv1connect.IdentityServiceClient
	User     userv1connect.UserServiceClient
	Decision decisionv1connect.DecisionServiceClient
	Minutes  minutesv1connect.MinutesServiceClient
	Note     notev1connect.NoteServiceClient
	Task     taskv1connect.TaskServiceClient
	Slides   slidesv1connect.SlidesServiceClient
	Archive  archivev1connect.ArchiveReadServiceClient
	Changes  changesv1connect.ArchiveChangesServiceClient
	Document documentv1connect.DocumentServiceClient
	Tenant   tenantv1connect.TenantServiceClient
	Wiki     wikiv1connect.WikiServiceClient
	Ingest   ingestv1connect.IngestServiceClient
}

// NewClients returns clients for baseURL that use hc (nil: a new default client) and the
// interceptors, for example auth.Bearer. They use the Connect protocol.
func NewClients(baseURL string, hc *http.Client, interceptors ...connect.ClientInterceptor) Clients {
	if hc == nil {
		hc = &http.Client{Transport: http.DefaultTransport.(*http.Transport).Clone()}
	}
	c := connect.NewClient(connecthttp.NewTransport(hc, baseURL), interceptors...)
	return Clients{
		Commands: sessioncommandsv1connect.NewSessionCommandsServiceClient(c),
		Guest:    guestcommandsv1connect.NewGuestCommandsServiceClient(c),
		Stream:   sessionstreamv1connect.NewSessionStreamServiceClient(c),
		Import:   sessionimportv1connect.NewSessionImportServiceClient(c),
		Activity: sessionactivityv1connect.NewSessionActivityServiceClient(c),
		Sessions: sessionlistv1connect.NewSessionListServiceClient(c),
		Identity: identityv1connect.NewIdentityServiceClient(c),
		User:     userv1connect.NewUserServiceClient(c),
		Decision: decisionv1connect.NewDecisionServiceClient(c),
		Minutes:  minutesv1connect.NewMinutesServiceClient(c),
		Note:     notev1connect.NewNoteServiceClient(c),
		Task:     taskv1connect.NewTaskServiceClient(c),
		Slides:   slidesv1connect.NewSlidesServiceClient(c),
		Archive:  archivev1connect.NewArchiveReadServiceClient(c),
		Changes:  changesv1connect.NewArchiveChangesServiceClient(c),
		Document: documentv1connect.NewDocumentServiceClient(c),
		Tenant:   tenantv1connect.NewTenantServiceClient(c),
		Wiki:     wikiv1connect.NewWikiServiceClient(c),
		Ingest:   ingestv1connect.NewIngestServiceClient(c),
	}
}

// StartFake serves a fake in this process, for blocks whose test needs another block.
// register adds the fake handlers, for example sessioncommandsv1connect.RegisterSessionCommandsServiceHandler.
func StartFake(t testing.TB, register func(*connect.Server)) string {
	t.Helper()
	cs := connect.NewServer()
	register(cs)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, cs)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

// Run runs a binary to completion and returns stdout, stderr and the exit code.
func Run(t testing.TB, name string, env []string, args ...string) (string, string, int) {
	t.Helper()
	return RunStdin(t, name, env, nil, args...)
}

// RunStdin is Run with a standard input.
func RunStdin(t testing.TB, name string, env []string, stdin io.Reader, args ...string) (string, string, int) {
	t.Helper()
	return RunIn(t, "", name, env, stdin, args...)
}

// RunIn is RunStdin in the working directory dir ("" for the directory of the test).
func RunIn(t testing.TB, dir, name string, env []string, stdin io.Reader, args ...string) (string, string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, Binary(t, name), args...)
	cmd.Env = append(Environ(), env...)
	setDir(cmd, dir)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.Stdin = &out, &errb, stdin
	err := cmd.Run()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		t.Fatalf("run %s: %v", name, err)
	}
	return out.String(), errb.String(), cmd.ProcessState.ExitCode()
}

// setDir runs cmd in dir ("" for the directory of the test) and sets PWD to it. Go does that only
// for a command without an own environment. Without PWD, a program that asks for its working
// directory gets the resolved path, which differs from dir where a temporary folder lies below a
// link (on macOS /var is a link to /private/var).
func setDir(cmd *exec.Cmd, dir string) {
	cmd.Dir = dir
	if dir != "" {
		cmd.Env = append(cmd.Env, "PWD="+dir)
	}
}

// Environ is the environment of the test process for a program that a test starts, without the
// OFFICE_* variables of the developer or the cloud session (for example OFFICE_HUB or
// OFFICE_TENANT). The office reads its configuration from them, so they would reach a hub other
// than the test hub, or change what a test checks. A test sets the variables it needs itself.
//
// It also keeps the user of the machine out of the tests:
//   - HOME is an empty directory, so that a program does not read or write the real home of the
//     developer. A test that needs a home directory sets HOME itself. A test that needs a
//     configuration folder sets XDG_CONFIG_HOME, which the client honors on every system.
//   - XDG_DATA_HOME stays where the real one is, so that the models of the ears are found.
//   - LC_ALL is C, so that the output of Git and other tools is English, which the tests check.
func Environ() []string {
	homeOnce.Do(func() {
		realHome, _ = os.UserHomeDir()
		emptyHome, _ = os.MkdirTemp("", "office-contracttest-home-")
	})
	var out []string
	hasData := false
	for _, kv := range os.Environ() {
		switch {
		case strings.HasPrefix(strings.ToUpper(kv), "HTTPS_PROXY="), strings.HasPrefix(strings.ToUpper(kv), "HTTP_PROXY="),
			strings.HasPrefix(strings.ToUpper(kv), "NO_PROXY="), strings.HasPrefix(strings.ToUpper(kv), "ALL_PROXY="):
		case strings.HasPrefix(kv, "OFFICE_"), strings.HasPrefix(kv, "HOME="), strings.HasPrefix(kv, "LC_"),
			strings.HasPrefix(kv, "LANG="), strings.HasPrefix(kv, "LANGUAGE="):
		case strings.HasPrefix(kv, "PATH="):
			// The fake nono comes first, so that a test of the agent runner does not need the
			// real tool (see FakeNonoDir).
			out = append(out, "PATH="+fakeNonoDir()+string(os.PathListSeparator)+strings.TrimPrefix(kv, "PATH="))
		default:
			hasData = hasData || strings.HasPrefix(kv, "XDG_DATA_HOME=")
			out = append(out, kv)
		}
	}
	out = append(out, "HOME="+emptyHome, "LC_ALL=C")
	// No test reaches the internet: a program that honours the proxy variables gets a proxy that
	// refuses every connection. The hub and the doubles of a test listen on this computer, which
	// the clients reach without a proxy.
	out = append(out, "HTTPS_PROXY="+deadProxy, "https_proxy="+deadProxy, "HTTP_PROXY="+deadProxy, "http_proxy="+deadProxy,
		"NO_PROXY=127.0.0.1,localhost,::1", "no_proxy=127.0.0.1,localhost,::1")
	if !hasData && realHome != "" {
		out = append(out, "XDG_DATA_HOME="+filepath.Join(realHome, ".local", "share"))
	}
	return out
}

// deadProxy is the proxy of every process of a test: nothing listens there.
const deadProxy = "http://127.0.0.1:1"

var (
	homeOnce            sync.Once
	realHome, emptyHome string
)

// WriteExecutable writes an executable file that a test starts afterwards.
//
// A fork in another goroutine can copy the open write descriptor and keep it until its exec. Then
// starting the new file fails with "text file busy". Holding syscall.ForkLock for reading keeps
// every fork out until the file is closed. Parallel writes do not block each other.
func WriteExecutable(path string, data []byte) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(path, data, 0o755)
}

var (
	fakeNonoOnce sync.Once
	fakeNonoPath string
)

// FakeNonoVersion is the version that the fake nono reports unless a test sets NONO_DOUBLE_VERSION.
// It is the version that the runner is built for (agentrunner.NonoVersion).
const FakeNonoVersion = "0.82.0"

// fakeNonoDir returns a directory with a program "nono" for the tests of the agent runner. It
// answers "nono --version" with the version of NONO_DOUBLE_VERSION or FakeNonoVersion. For
// "nono run OPTIONS -- COMMAND", it appends its arguments as one line to the file
// NONO_DOUBLE_RECORD and copies the profile (--profile FILE) to NONO_DOUBLE_RECORD.profile (both
// only if the variable is set), and starts COMMAND without a sandbox. Environ puts it first in the
// PATH of every process of a test, so that the tests of the agent runner need no real nono. A test
// of the sandbox itself replaces PATH.
func fakeNonoDir() string {
	fakeNonoOnce.Do(func() {
		dir, err := os.MkdirTemp("", "office-contracttest-nono-")
		if err != nil {
			return
		}
		script := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "nono ${NONO_DOUBLE_VERSION:-` + FakeNonoVersion + `}"; exit 0; fi
if [ "$1" = "run" ]; then
  if [ -n "$NONO_DOUBLE_RECORD" ]; then echo "$*" >> "$NONO_DOUBLE_RECORD"; fi
  shift
  while [ $# -gt 0 ] && [ "$1" != "--" ]; do
    if [ "$1" = "--profile" ] && [ -n "$NONO_DOUBLE_RECORD" ]; then cp "$2" "$NONO_DOUBLE_RECORD.profile"; fi
    shift
  done
  shift
  exec "$@"
fi
echo "the fake nono answers --version and run only" >&2
exit 1
`
		if os.WriteFile(filepath.Join(dir, "nono"), []byte(script), 0o755) != nil {
			return
		}
		// A test never starts a real harness: these names come before the real programs in the
		// PATH and fail at once. A test names the ACP test double in harness/<kind>.yaml instead.
		for _, h := range []string{"kiro-cli", "opencode", "claude-agent-acp"} {
			stub := "#!/bin/sh\necho \"" + h + " is not started in a test: name the ACP test double in harness/<kind>.yaml (contracttest.HarnessFile)\" >&2\nexit 97\n"
			if os.WriteFile(filepath.Join(dir, h), []byte(stub), 0o755) != nil {
				return
			}
		}
		fakeNonoPath = dir
	})
	return fakeNonoPath
}
