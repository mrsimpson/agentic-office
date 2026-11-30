package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/mrsimpson/agentic-office/client/update/control"
)

const (
	// maxManifest bounds the manifest and its signature: they are small text files.
	maxManifest = 1 << 20
	// maxBinary bounds the archive and the file inside it.
	maxBinary = 512 << 20
	// selfCheckTimeout bounds the run of the new binary with "version".
	selfCheckTimeout = 15 * time.Second
	// manifestTimeout bounds the load of the manifest and its signature.
	manifestTimeout = 30 * time.Second
	// archiveTimeout bounds the load of the archive.
	archiveTimeout = 15 * time.Minute
)

type updater struct {
	opts     control.Options
	base     string
	keys     []ed25519.PublicKey
	insecure bool
	current  string
	goos     string
	goarch   string
}

// New returns an Updater for the options (if-update).
func New(o control.Options) control.Updater {
	base, keys, insecure := source()
	return &updater{opts: o, base: base, keys: keys, insecure: insecure,
		current: currentVersion(o.Current), goos: runtime.GOOS, goarch: runtime.GOARCH}
}

func (u *updater) logf(format string, args ...any) {
	if u.opts.Logf != nil {
		u.opts.Logf(format, args...)
	}
}

// decodeKeys turns base64 strings into public keys and skips what is not a key.
func decodeKeys(in []string) []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, s := range in {
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
		if err == nil && len(b) == ed25519.PublicKeySize {
			out = append(out, ed25519.PublicKey(b))
		}
	}
	return out
}

func (u *updater) assetName() string { return "office-" + u.goos + "-" + u.goarch + ".tar.gz" }

// httpClient refuses a redirect to a plain HTTP address, so a release loaded over HTTPS stays on
// HTTPS. The build for tests allows HTTP on a loopback address.
func (u *updater) httpClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" && !u.insecure {
			return fmt.Errorf("refusing a redirect to %s", req.URL.Redacted())
		}
		return nil
	}}
}

// get starts a GET request. A 404 is ErrNoRelease, any other failure is ErrFetch.
func (u *updater) get(ctx context.Context, address string, timeout time.Duration) (*http.Response, context.CancelFunc, error) {
	if !strings.HasPrefix(address, "https://") && !(u.insecure && strings.HasPrefix(address, "http://")) {
		return nil, nil, fmt.Errorf("%w: %s is not an HTTPS address", control.ErrFetch, address)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("%w: %v", control.ErrFetch, err)
	}
	req.Header.Set("User-Agent", "office-update")
	res, err := u.httpClient(timeout).Do(req)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("%w: %v", control.ErrFetch, err)
	}
	switch {
	case res.StatusCode == http.StatusNotFound:
		res.Body.Close()
		cancel()
		return nil, nil, fmt.Errorf("%w: %s was not found", control.ErrNoRelease, address)
	case res.StatusCode != http.StatusOK:
		res.Body.Close()
		cancel()
		return nil, nil, fmt.Errorf("%w: %s answered %s", control.ErrFetch, address, res.Status)
	}
	return res, cancel, nil
}

func (u *updater) getSmall(ctx context.Context, address string) ([]byte, error) {
	res, cancel, err := u.get(ctx, address, manifestTimeout)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxManifest+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", control.ErrFetch, err)
	}
	if len(b) > maxManifest {
		return nil, fmt.Errorf("%w: %s is too large", control.ErrBadManifest, address)
	}
	return b, nil
}

// Plan implements control.Updater.
func (u *updater) Plan(ctx context.Context, opts control.PlanOptions) (control.Plan, error) {
	if len(u.keys) == 0 {
		return control.Plan{}, control.ErrNoKeys
	}
	dir := u.base + "/latest/download/"
	if opts.Version != "" {
		if !isRelease(opts.Version) {
			return control.Plan{}, fmt.Errorf("%w: %q", control.ErrBadTag, opts.Version)
		}
		dir = u.base + "/download/" + opts.Version + "/"
	}
	data, err := u.getSmall(ctx, dir+manifestName)
	if err != nil {
		return control.Plan{}, err
	}
	sig, err := u.getSmall(ctx, dir+signatureName)
	if err != nil {
		return control.Plan{}, err
	}
	m, err := verified(u.keys, data, sig)
	if err != nil {
		return control.Plan{}, err
	}
	// The manifest must be the one of the release that was asked for. Without this, an attacker who
	// can serve files could answer a request for one tag with the signed manifest of another.
	if opts.Version != "" && m.Tag != opts.Version {
		return control.Plan{}, fmt.Errorf("%w: it is the manifest of %s, not of %s", control.ErrBadManifest, m.Tag, opts.Version)
	}
	asset := u.assetName()
	sum, ok := m.Assets[asset]
	if !ok {
		return control.Plan{}, fmt.Errorf("%w: %s has no %s", control.ErrNoAsset, m.Tag, asset)
	}
	exe, err := u.executable()
	if err != nil {
		return control.Plan{}, err
	}
	p := control.Plan{Current: u.current, CurrentIsRelease: isRelease(u.current), Target: m.Tag, Action: control.ActionUpdate, Asset: asset, SHA256: sum,
		ArchiveURL: u.base + "/download/" + m.Tag + "/" + asset, NotesURL: u.base + "/tag/" + m.Tag, Executable: exe}
	if isRelease(u.current) {
		switch c := compare(m.Tag, u.current); {
		case c == 0:
			p.Action = control.ActionCurrent
		case c < 0 && opts.Version != "":
			p.Action = control.ActionDowngrade
		case c < 0:
			p.Action = control.ActionAhead
		}
	}
	return p, nil
}

// executable is the file that Apply replaces: the binary itself, not a link to it.
func (u *updater) executable() (string, error) {
	exe := u.opts.Executable
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return "", err
		}
	}
	exe, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return filepath.Abs(exe)
}

// Apply implements control.Updater.
func (u *updater) Apply(ctx context.Context, plan control.Plan, opts control.ApplyOptions) (control.Result, error) {
	if plan.Action != control.ActionUpdate && plan.Action != control.ActionDowngrade {
		return control.Result{}, control.ErrNothingToDo
	}
	if !isRelease(u.current) && !opts.Force {
		return control.Result{}, fmt.Errorf("%w (%q)", control.ErrNotRelease, u.current)
	}
	// The plan is data that came through the caller. The tag and the checksum must be well formed
	// before they decide anything, and the archive comes from the address that this client builds.
	if !isRelease(plan.Target) || !sha256Pattern.MatchString(plan.SHA256) || plan.Asset != u.assetName() {
		return control.Result{}, fmt.Errorf("%w: the plan is not valid", control.ErrBadManifest)
	}
	exe, err := u.executable()
	if err != nil {
		return control.Result{}, err
	}
	dir := filepath.Dir(exe)

	archive, err := os.CreateTemp(dir, ".office-update-archive-*")
	if err != nil {
		return control.Result{}, fmt.Errorf("%w: %s: %v", control.ErrNotWritable, dir, err)
	}
	defer os.Remove(archive.Name())
	defer archive.Close()

	u.logf("loading %s", plan.Asset)
	if err := u.download(ctx, u.base+"/download/"+plan.Target+"/"+plan.Asset, archive, plan.SHA256); err != nil {
		return control.Result{}, err
	}

	staged, err := os.CreateTemp(dir, ".office-update-binary-*")
	if err != nil {
		return control.Result{}, fmt.Errorf("%w: %s: %v", control.ErrNotWritable, dir, err)
	}
	defer os.Remove(staged.Name())
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		staged.Close()
		return control.Result{}, err
	}
	err = unpackOne(archive, staged)
	if cerr := staged.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return control.Result{}, err
	}
	if err := os.Chmod(staged.Name(), 0o755); err != nil {
		return control.Result{}, err
	}

	u.logf("checking the new binary")
	if err := selfCheck(ctx, staged.Name(), plan.Target); err != nil {
		return control.Result{}, err
	}

	previous := exe + ".old"
	if err := swap(exe, staged.Name(), previous); err != nil {
		return control.Result{}, err
	}
	return control.Result{Installed: plan.Target, Executable: exe, Previous: previous}, nil
}

// download loads the archive into f and compares its SHA-256 with want while it streams.
func (u *updater) download(ctx context.Context, address string, f *os.File, want string) error {
	res, cancel, err := u.get(ctx, address, archiveTimeout)
	if err != nil {
		return err
	}
	defer cancel()
	defer res.Body.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(res.Body, maxBinary+1))
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrFetch, err)
	}
	if n > maxBinary {
		return fmt.Errorf("%w: the archive is larger than %d bytes", control.ErrChecksum, int64(maxBinary))
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("%w: got %s, the signed manifest says %s", control.ErrChecksum, got, want)
	}
	return nil
}

// unpackOne copies the one regular file "office" of the tar archive to w. Any other entry, a
// second entry, a link or a file that is too large is refused. No path of the archive is used.
func unpackOne(r io.Reader, w io.Writer) error {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrBadArchive, err)
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	h, err := tr.Next()
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrBadArchive, err)
	}
	if h.Typeflag != tar.TypeReg || h.Name != "office" || h.Size <= 0 || h.Size > maxBinary {
		return fmt.Errorf("%w: first entry is %q", control.ErrBadArchive, h.Name)
	}
	n, err := io.Copy(w, io.LimitReader(tr, h.Size))
	if err != nil || n != h.Size {
		return fmt.Errorf("%w: the file \"office\" is cut off", control.ErrBadArchive)
	}
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: more than one entry", control.ErrBadArchive)
	}
	return nil
}

// selfCheck runs the new binary with "version" and requires the tag as the only output. A binary
// of the wrong architecture, a damaged one or one that is another release fails here, before it
// replaces the working one.
func selfCheck(ctx context.Context, path, tag string) error {
	ctx, cancel := context.WithTimeout(ctx, selfCheckTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	cmd.Env = append(os.Environ(), "OFFICE_NO_UPDATE_CHECK=1")
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("%w: %v", control.ErrSelfCheck, err)
	}
	if got := strings.TrimSpace(string(out)); got != tag {
		return fmt.Errorf("%w: it says %q, expected %q", control.ErrSelfCheck, got, tag)
	}
	return nil
}

// swap puts the staged file in place of exe and keeps the old file as previous. exe never stops
// existing: the old file gets a second name first, then one rename replaces exe. Where a hard link
// is not possible, the old file is renamed, and renamed back if the second rename fails.
func swap(exe, staged, previous string) error {
	if err := os.Remove(previous); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %v", control.ErrNotWritable, err)
	}
	if err := os.Link(exe, previous); err == nil {
		if err := os.Rename(staged, exe); err != nil {
			os.Remove(previous)
			return err
		}
		return nil
	}
	if err := os.Rename(exe, previous); err != nil {
		return fmt.Errorf("%w: %v", control.ErrNotWritable, err)
	}
	if err := os.Rename(staged, exe); err != nil {
		if rerr := os.Rename(previous, exe); rerr != nil {
			return fmt.Errorf("%w; the old binary is at %s: %v", err, previous, rerr)
		}
		return err
	}
	return nil
}
