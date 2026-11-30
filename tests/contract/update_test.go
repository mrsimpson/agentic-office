package contract

// Contract test of the client updater (if-update) through the office CLI: "office update" and the
// hint. The tests run a copy of the build office-fakerelease against a fake release server on a
// loopback address. That build differs from the real client only in where it loads the release
// from and which keys it trusts. The "office" in the archives is a small shell script that
// prints its version, so the self-check of the update runs for real.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// release is a fake release host: the files of the releases and a count of the requests.
type release struct {
	t    *testing.T
	priv ed25519.PrivateKey
	pub  string // base64, as the client takes it
	srv  *httptest.Server

	mu    sync.Mutex
	files map[string][]byte
	hits  map[string]int
}

func newRelease(t *testing.T) *release {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	r := &release{t: t, priv: priv, pub: base64.StdEncoding.EncodeToString(pub),
		files: map[string][]byte{}, hits: map[string]int{}}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.mu.Lock()
		b, ok := r.files[q.URL.Path]
		r.hits[q.URL.Path]++
		r.mu.Unlock()
		if !ok {
			http.NotFound(w, q)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *release) requests() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.hits {
		n += c
	}
	return n
}

// entry is one file of a tar archive.
type entry struct {
	name, body string
	mode       byte
}

// version is a script that prints tag, the stand-in for a client of that release.
func version(tag string) []entry {
	return []entry{{name: "office", body: "#!/bin/sh\necho " + tag + "\n", mode: tar.TypeReg}}
}

func tarball(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.mode, Mode: 0o755, Size: int64(len(e.body))}
		if e.mode == tar.TypeSymlink {
			h.Linkname, h.Size = e.body, 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// publication says how a release is made. The zero value is a good release of the tag, signed
// with the key of the host, and the latest one.
type publication struct {
	entries     []entry // the archive; default: version(tag)
	manifestTag string  // the tag in the manifest; default: tag
	wrongSum    bool    // the manifest names another checksum
	signer      ed25519.PrivateKey
	notLatest   bool
	noSignature bool
}

func (r *release) publish(tag string, p publication) {
	r.t.Helper()
	if p.entries == nil {
		p.entries = version(tag)
	}
	if p.manifestTag == "" {
		p.manifestTag = tag
	}
	if p.signer == nil {
		p.signer = r.priv
	}
	archive := tarball(r.t, p.entries)
	sum := sha256.Sum256(archive)
	sumHex := hex.EncodeToString(sum[:])
	if p.wrongSum {
		sumHex = strings.Repeat("0", 64)
	}
	asset := "office-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
	manifest, err := json.Marshal(map[string]any{"format": 1, "tag": p.manifestTag, "assets": map[string]string{asset: sumHex}})
	if err != nil {
		r.t.Fatal(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	dirs := []string{"/download/" + tag + "/"}
	if !p.notLatest {
		dirs = append(dirs, "/latest/download/")
	}
	for _, d := range dirs {
		r.files[d+asset] = archive
		r.files[d+"release-manifest.json"] = manifest
		if !p.noSignature {
			r.files[d+"release-manifest.json.sig"] = ed25519.Sign(p.signer, manifest)
		}
	}
}

// installed copies the build office-fakerelease to dir/office and returns its path.
func installed(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(contracttest.Binary(t, "office-fakerelease"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "office")
	if err := contracttest.WriteExecutable(p, b); err != nil {
		t.Fatal(err)
	}
	return p
}

// client is an installed copy of the client, running as the given version.
type client struct {
	t   *testing.T
	exe string
	env []string
}

func newClient(t *testing.T, r *release, running string, extra ...string) *client {
	t.Helper()
	env := []string{"OFFICE_RELEASE_URL=" + r.srv.URL, "OFFICE_RELEASE_KEYS=" + r.pub, "OFFICE_RELEASE_VERSION=" + running,
		"OFFICE_RUNTIME_DIR=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir(), "HOME=" + t.TempDir(), "XDG_CACHE_HOME=" + t.TempDir()}
	return &client{t: t, exe: installed(t, t.TempDir()), env: append(env, extra...)}
}

// run runs the installed client with a standard input and returns stdout, stderr and the exit code.
func (c *client) run(stdin string, args ...string) (string, string, int) {
	c.t.Helper()
	cmd := exec.Command(c.exe, args...)
	cmd.Env = append(contracttest.Environ(), c.env...)
	cmd.Stdin = strings.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		c.t.Fatal(err)
	}
	return out.String(), errb.String(), code
}

// says returns what the file at path prints for "version": the installed client or a script.
func says(t *testing.T, path string) string {
	t.Helper()
	b, err := exec.Command(path, "version").Output()
	if err != nil {
		t.Fatalf("%s version: %v", path, err)
	}
	return strings.TrimSpace(string(b))
}

func digest(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// untouched checks that nothing was installed: the binary is as before and no file is left
// beside it.
func (c *client) untouched(before string) {
	c.t.Helper()
	if got := digest(c.t, c.exe); got != before {
		c.t.Errorf("the binary changed")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(c.exe), "*"))
	if len(left) != 1 {
		c.t.Errorf("files beside the binary: %v", left)
	}
}

func TestUpdateInstallsTheLatestRelease(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.2.0", publication{notLatest: true})
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.2.0")
	old := digest(t, c.exe)

	out, errs, code := c.run("", "update", "--yes", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if res["target"] != "v1.3.0" || res["installed"] != true || res["action"] != "update" {
		t.Errorf("result: %s", out)
	}
	if got := says(t, c.exe); got != "v1.3.0" {
		t.Errorf("the installed binary says %q", got)
	}
	if got := digest(t, c.exe+".old"); got != old {
		t.Errorf("the old binary is not kept as office.old")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(c.exe), ".office-update-*"))
	if len(left) != 0 {
		t.Errorf("temporary files are left: %v", left)
	}
	info, err := os.Stat(c.exe)
	if err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the new binary is not executable: %v %v", info, err)
	}
}

func TestUpdateCheckChangesNothing(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.2.0")
	before := digest(t, c.exe)

	out, errs, code := c.run("", "update", "--check", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	var res map[string]any
	_ = json.Unmarshal([]byte(out), &res)
	if res["updateAvailable"] != true || res["installed"] != false || res["target"] != "v1.3.0" {
		t.Errorf("result: %s", out)
	}
	if res["sha256"] == "" || res["notes"] == "" {
		t.Errorf("the plan does not show the checksum and the notes: %s", out)
	}
	c.untouched(before)

	r.mu.Lock()
	archiveHits := r.hits["/download/v1.3.0/office-"+runtime.GOOS+"-"+runtime.GOARCH+".tar.gz"]
	r.mu.Unlock()
	if archiveHits != 0 {
		t.Errorf("--check loaded the archive")
	}
}

func TestUpdateWhenCurrent(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.3.0")
	before := digest(t, c.exe)
	out, _, code := c.run("", "update", "--yes")
	if code != 0 || !strings.Contains(out, "latest release") {
		t.Errorf("exit %d: %s", code, out)
	}
	c.untouched(before)
}

func TestUpdateAsksAndObeysTheAnswer(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.2.0", "OFFICE_FAKE_TERMINAL=1")
	before := digest(t, c.exe)

	_, errs, code := c.run("n\n", "update")
	if code == 0 || !strings.Contains(errs, "v1.3.0") || !strings.Contains(errs, "SHA-256") {
		t.Errorf("a no must stop it and the question must show the plan; exit %d: %s", code, errs)
	}
	c.untouched(before)

	_, errs, code = c.run("y\n", "update")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	if got := says(t, c.exe); got != "v1.3.0" {
		t.Errorf("the installed binary says %q", got)
	}
}

func TestUpdateWithoutTerminalNeedsYes(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.2.0")
	before := digest(t, c.exe)
	_, errs, code := c.run("y\n", "update")
	if code != 2 || !strings.Contains(errs, "--yes") {
		t.Errorf("exit %d: %s", code, errs)
	}
	c.untouched(before)
}

// updateRefused runs "office update --yes" and checks that it fails, says why and changes nothing.
func updateRefused(t *testing.T, c *client, why string, args ...string) {
	t.Helper()
	before := digest(t, c.exe)
	_, errs, code := c.run("", append([]string{"update", "--yes"}, args...)...)
	if code == 0 {
		t.Errorf("the update worked, but it must be refused (%s)", why)
	}
	if !strings.Contains(errs, why) {
		t.Errorf("the message does not say %q: %s", why, errs)
	}
	c.untouched(before)
}

func TestUpdateRefusesWhatTheSignatureDoesNotCover(t *testing.T) {
	t.Parallel()
	_, other, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		p    publication
		args []string
		why  string
	}{
		{name: "signed with another key", p: publication{signer: other}, why: "signature"},
		{name: "no signature file", p: publication{noSignature: true}, why: "signed release"},
		{name: "archive with another checksum", p: publication{wrongSum: true}, why: "signed checksum"},
		{name: "archive with another file name", p: publication{entries: []entry{{name: "evil", body: "#!/bin/sh\necho v1.3.0\n", mode: tar.TypeReg}}}, why: "office"},
		{name: "archive with a path", p: publication{entries: []entry{{name: "../office", body: "#!/bin/sh\necho v1.3.0\n", mode: tar.TypeReg}}}, why: "office"},
		{name: "archive with a link", p: publication{entries: []entry{{name: "office", body: "/bin/sh", mode: tar.TypeSymlink}}}, why: "office"},
		{name: "archive with two files", p: publication{entries: append(version("v1.3.0"), entry{name: "extra", body: "x", mode: tar.TypeReg})}, why: "more than one"},
		{name: "new binary says another version", p: publication{entries: version("v9.9.9")}, why: "expected version"},
		{name: "new binary does not run", p: publication{entries: []entry{{name: "office", body: "not a program", mode: tar.TypeReg}}}, why: "expected version"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelease(t)
			r.publish("v1.3.0", tc.p)
			updateRefused(t, newClient(t, r, "v1.2.0"), tc.why, tc.args...)
		})
	}
}

// The manifest of one release must not pass for another: with --version the client asks for the
// files of a tag and gets the signed manifest of a newer one.
func TestUpdateRefusesTheManifestOfAnotherTag(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	// The files that the host serves for v1.1.0 are the signed ones of v1.3.0.
	r.mu.Lock()
	for _, f := range []string{"release-manifest.json", "release-manifest.json.sig", "office-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"} {
		r.files["/download/v1.1.0/"+f] = r.files["/download/v1.3.0/"+f]
	}
	r.mu.Unlock()
	updateRefused(t, newClient(t, r, "v1.2.0"), "not of v1.1.0", "--version", "v1.1.0")
}

func TestUpdateRefusesABadVersionArgument(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	c := newClient(t, r, "v1.2.0")
	for _, v := range []string{"latest", "1.2.3", "v1.2", "v1.2.3/../x", "v1.2.3-rc1"} {
		_, errs, code := c.run("", "update", "--yes", "--version", v)
		if code != 2 || !strings.Contains(errs, "release tag") {
			t.Errorf("--version %q: exit %d: %s", v, code, errs)
		}
	}
	if n := r.requests(); n != 0 {
		t.Errorf("the client asked the host %d times for a tag that cannot be one", n)
	}
}

func TestUpdateReleaseBuildRules(t *testing.T) {
	t.Parallel()
	t.Run("a build that is no release needs force", func(t *testing.T) {
		t.Parallel()
		r := newRelease(t)
		r.publish("v1.3.0", publication{})
		c := newClient(t, r, "v0.0.1-5-gabcdef-dirty")
		updateRefused(t, c, "not a release build")
		_, errs, code := c.run("", "update", "--yes", "--force")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errs)
		}
		if got := says(t, c.exe); got != "v1.3.0" {
			t.Errorf("the installed binary says %q", got)
		}
	})
	t.Run("a downgrade needs the version", func(t *testing.T) {
		t.Parallel()
		r := newRelease(t)
		r.publish("v1.1.0", publication{notLatest: true})
		r.publish("v1.2.0", publication{})
		c := newClient(t, r, "v1.3.0")
		before := digest(t, c.exe)
		out, _, code := c.run("", "update", "--yes")
		if code != 0 || !strings.Contains(out, "newer than the latest") {
			t.Errorf("exit %d: %s", code, out)
		}
		c.untouched(before)

		_, errs, code := c.run("", "update", "--yes", "--version", "v1.1.0")
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errs)
		}
		if got := says(t, c.exe); got != "v1.1.0" {
			t.Errorf("the installed binary says %q", got)
		}
	})
}

func TestUpdateReadOnlyDirectory(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes to a read-only directory")
	}
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.2.0")
	before := digest(t, c.exe)
	dir := filepath.Dir(c.exe)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	_, errs, code := c.run("", "update", "--yes")
	if code == 0 || !strings.Contains(errs, "not writable") {
		t.Errorf("exit %d: %s", code, errs)
	}
	if got := digest(t, c.exe); got != before {
		t.Errorf("the binary changed")
	}
}

func TestUpdateWithoutAKeyInstallsNothing(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := newClient(t, r, "v1.2.0", "OFFICE_RELEASE_KEYS=")
	updateRefused(t, c, "no release key")
	if n := r.requests(); n != 0 {
		t.Errorf("the client asked the host %d times although it cannot check anything", n)
	}
}

// The real client has a fixed release host and a fixed key list: the variables of the test build
// do nothing. The proxy points to a closed port, so the test never reaches the real host.
func TestOfficeUpdateIgnoresTheVariablesOfTheTestBuild(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	env := []string{"OFFICE_RELEASE_URL=" + r.srv.URL, "OFFICE_RELEASE_KEYS=" + r.pub, "OFFICE_RELEASE_VERSION=v1.2.0",
		"HTTPS_PROXY=http://127.0.0.1:1", "https_proxy=http://127.0.0.1:1",
		"XDG_CONFIG_HOME=" + t.TempDir(), "OFFICE_RUNTIME_DIR=" + t.TempDir()}
	_, errs, code := contracttest.Run(t, "office", env, "update", "--check")
	if code == 0 {
		t.Errorf("the real client reached a release: %s", errs)
	}
	if strings.Contains(errs, "no release key") {
		t.Errorf("the real client has no key pinned: %s", errs)
	}
	if n := r.requests(); n != 0 {
		t.Errorf("the real client asked the fake host %d times", n)
	}
}

func TestUpdateHelp(t *testing.T) {
	t.Parallel()
	out, _, code := contracttest.Run(t, "office", helpEnv(t), "update", "--help")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"--check", "--yes", "--version", "--force", "OFFICE_NO_UPDATE_CHECK", ".old"} {
		if !strings.Contains(out, want) {
			t.Errorf("the help does not mention %s:\n%s", want, out)
		}
	}
}

// opensslVector signs with openssl, the tool of the release pipeline, and checks that the client
// accepts the signature: Go and openssl agree on ed25519 over the bytes of the manifest.
func TestUpdateAcceptsASignatureMadeByOpenssl(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	key := filepath.Join(dir, "key.pem")
	if out, err := exec.Command("openssl", "genpkey", "-algorithm", "ed25519", "-out", key).CombinedOutput(); err != nil {
		t.Skipf("openssl cannot make an ed25519 key: %v %s", err, out)
	}
	der, err := exec.Command("openssl", "pkey", "-in", key, "-pubout", "-outform", "DER").Output()
	if err != nil || len(der) < 32 {
		t.Skipf("openssl cannot write the public key: %v", err)
	}
	pub := base64.StdEncoding.EncodeToString(der[len(der)-32:]) // the raw key ends the DER form

	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	// Replace the signature of the host by the one that openssl makes over the same manifest.
	manifest := filepath.Join(dir, "release-manifest.json")
	r.mu.Lock()
	body := r.files["/latest/download/release-manifest.json"]
	r.mu.Unlock()
	if err := os.WriteFile(manifest, body, 0o600); err != nil {
		t.Fatal(err)
	}
	sig := filepath.Join(dir, "release-manifest.json.sig")
	if out, err := exec.Command("openssl", "pkeyutl", "-sign", "-rawin", "-inkey", key, "-in", manifest, "-out", sig).CombinedOutput(); err != nil {
		t.Skipf("openssl cannot sign ed25519 with -rawin: %v %s", err, out)
	}
	sigBytes, err := os.ReadFile(sig)
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	r.files["/latest/download/release-manifest.json.sig"] = sigBytes
	r.mu.Unlock()

	c := newClient(t, r, "v1.2.0", "OFFICE_RELEASE_KEYS="+pub)
	out, errs, code := c.run("", "update", "--check", "--json")
	if code != 0 || !strings.Contains(out, `"target":"v1.3.0"`) {
		t.Errorf("exit %d: %s %s", code, out, errs)
	}
}

func TestUpdateAcceptsEveryPinnedKey(t *testing.T) {
	t.Parallel()
	for _, signerFirst := range []bool{true, false} {
		name := "signed by the last key of the list"
		if signerFirst {
			name = "signed by the first key of the list"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRelease(t)
			r.publish("v1.3.0", publication{})
			otherPub, _, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			other := base64.StdEncoding.EncodeToString(otherPub)
			keys := other + "," + r.pub
			if signerFirst {
				keys = r.pub + "," + other
			}
			c := newClient(t, r, "v1.2.0", "OFFICE_RELEASE_KEYS="+keys)
			_, errs, code := c.run("", "update", "--yes")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errs)
			}
		})
	}
}

// hintClient runs as a person at a terminal. "office config show" is a short command that needs no
// hub.
func hintClient(t *testing.T, r *release, running string, extra ...string) *client {
	return newClient(t, r, running, append([]string{"OFFICE_FAKE_TERMINAL=1"}, extra...)...)
}

func TestHintNamesANewerReleaseOnce(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := hintClient(t, r, "v1.2.0")

	_, errs, code := c.run("", "config", "show")
	if code != 0 || !strings.Contains(errs, "v1.3.0 is available") || !strings.Contains(errs, "office update") ||
		!strings.Contains(errs, "OFFICE_NO_UPDATE_CHECK") {
		t.Fatalf("exit %d: %s", code, errs)
	}
	asked := r.requests()
	if asked == 0 {
		t.Fatal("the client did not ask the host")
	}
	_, errs, _ = c.run("", "config", "show")
	if strings.Contains(errs, "is available") {
		t.Errorf("the hint came twice for one tag: %s", errs)
	}
	if n := r.requests(); n != asked {
		t.Errorf("the client asked the host again within a day: %d requests, then %d", asked, n)
	}
}

func TestHintNamesAnotherNewerReleaseLater(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := hintClient(t, r, "v1.2.0")
	if _, errs, _ := c.run("", "config", "show"); !strings.Contains(errs, "v1.3.0 is available") {
		t.Fatalf("no hint: %s", errs)
	}
	// A day later the cache is old. Age it by the file.
	cache, _ := filepath.Glob(filepath.Join(envValue(c.env, "XDG_CACHE_HOME"), "agentic-office", "update-check.json"))
	if len(cache) == 0 {
		cache, _ = filepath.Glob(filepath.Join(envValue(c.env, "HOME"), "Library", "Caches", "agentic-office", "update-check.json"))
	}
	if len(cache) != 1 {
		t.Fatalf("no file of the last check (%v)", cache)
	}
	old := strings.Replace(`{"checked":"2020-01-01T00:00:00Z","latest":"v1.3.0","told":"v1.3.0"}`, "\n", "", -1)
	if err := os.WriteFile(cache[0], []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	r.publish("v1.4.0", publication{})
	if _, errs, _ := c.run("", "config", "show"); !strings.Contains(errs, "v1.4.0 is available") {
		t.Errorf("no hint for the newer release: %s", errs)
	}
}

func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v
		}
	}
	return ""
}

func TestHintIsSilent(t *testing.T) {
	t.Parallel()
	_, other, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		prepare func(r *release)
		running string
		extra   []string
		args    []string
		asks    bool // whether the client may ask the host
	}{
		{name: "up to date", running: "v1.3.0", asks: true},
		{name: "ahead of the latest release", running: "v1.4.0", asks: true},
		{name: "a bad signature", prepare: func(r *release) { r.publish("v1.3.0", publication{signer: other}) }, running: "v1.2.0", asks: true},
		{name: "an archive that does not match is no matter for the hint, but a manifest of no format is",
			prepare: func(r *release) {
				r.mu.Lock()
				r.files["/latest/download/release-manifest.json"] = []byte("{}")
				r.mu.Unlock()
			},
			running: "v1.2.0", asks: true},
		{name: "the opt-out", running: "v1.2.0", extra: []string{"OFFICE_NO_UPDATE_CHECK=1"}},
		{name: "output as JSON", running: "v1.2.0", args: []string{"--json"}},
		{name: "no terminal", running: "v1.2.0", extra: []string{"OFFICE_FAKE_TERMINAL=0"}},
		{name: "a build that is no release", running: "dev"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRelease(t)
			if tc.prepare != nil {
				tc.prepare(r)
			} else {
				r.publish("v1.3.0", publication{})
			}
			c := hintClient(t, r, tc.running, tc.extra...)
			_, errs, code := c.run("", append([]string{"config", "show"}, tc.args...)...)
			if code != 0 {
				t.Fatalf("the command failed: exit %d: %s", code, errs)
			}
			if strings.Contains(errs, "available") {
				t.Errorf("a hint appeared: %s", errs)
			}
			if n := r.requests(); n > 0 && !tc.asks {
				t.Errorf("the client asked the host %d times", n)
			}
		})
	}
}

func TestHintNeverFailsOrBlocksACommand(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := hintClient(t, r, "v1.2.0")
	r.srv.Close() // nobody answers
	_, errs, code := c.run("", "config", "show")
	if code != 0 || strings.Contains(errs, "available") {
		t.Errorf("exit %d: %s", code, errs)
	}
	// A failed check is not tried again at once.
	r2 := newRelease(t)
	r2.publish("v1.3.0", publication{})
	c2 := hintClient(t, r2, "v1.2.0", "OFFICE_RELEASE_URL="+r.srv.URL)
	c2.run("", "config", "show")
	c2.env = append(c2.env, "OFFICE_RELEASE_URL="+r2.srv.URL)
	c2.run("", "config", "show")
	if n := r2.requests(); n != 0 {
		t.Errorf("a check that failed was tried again within the hour: %d requests", n)
	}
}

func TestHintNotForLongRunningCommands(t *testing.T) {
	t.Parallel()
	r := newRelease(t)
	r.publish("v1.3.0", publication{})
	c := hintClient(t, r, "v1.2.0")
	// "update" itself prints the plan, never the hint line.
	_, errs, _ := c.run("", "update", "--check")
	if strings.Contains(errs, "is available (you run") {
		t.Errorf("office update printed the hint: %s", errs)
	}
}
