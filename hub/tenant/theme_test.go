package tenant_test

// Contract test of if-tenant-theme (the in-process reader of the themes) and of the style sheet
// that Tenants writes. tests/ cannot reach an in-process interface, so this test lies in the tree
// of Tenants, like the contract tests of the archive. It uses only interfaces: the Tenant API
// (the handler), the reader (package theme), and doubles of the interfaces that Tenants requires:
// the archive storage, the tenant roster and the token check (the caller in the context).

import (
	"archive/zip"
	"bytes"
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/hub/archive/storage"
	"github.com/mrsimpson/agentic-office/hub/identity/roster"
	"github.com/mrsimpson/agentic-office/hub/identity/tokencheck"
	"github.com/mrsimpson/agentic-office/hub/tenant"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
	"github.com/mrsimpson/agentic-office/hub/tenant/theme"
)

// memArchive is a double of storage.Archive: the files of one repository in memory.
type memArchive struct {
	storage.Archive
	mu    sync.Mutex
	files map[string][]byte
}

func (a *memArchive) Commit(_ context.Context, c storage.Change) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range c.Files {
		if err := storage.CheckPath(f.Path); err != nil {
			return "", err
		}
		if f.Remove {
			delete(a.files, f.Path)
		} else {
			a.files[f.Path] = append([]byte(nil), f.Data...)
		}
	}
	return "commit", nil
}

func (a *memArchive) paths(dir string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for p := range a.files {
		if dir == storage.Root || p == dir || strings.HasPrefix(p, dir+"/") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func (a *memArchive) List(_ context.Context, dir string) ([]string, error) { return a.paths(dir), nil }

func (a *memArchive) Read(_ context.Context, dir string) ([]storage.File, error) {
	var out []storage.File
	for _, p := range a.paths(dir) {
		a.mu.Lock()
		out = append(out, storage.File{Path: p, Data: a.files[p]})
		a.mu.Unlock()
	}
	return out, nil
}

type memArchives struct {
	storage.Archives
	hub *memArchive
}

func (a memArchives) Hub() storage.Archive { return a.hub }

// fakeRoster is a double of roster.Roster.
type fakeRoster struct {
	roster.Roster
	mu      sync.Mutex
	tenants []roster.Tenant
}

func (r *fakeRoster) Tenants(context.Context) ([]roster.Tenant, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.tenants), nil
}

func (r *fakeRoster) end(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.tenants {
		if r.tenants[i].ID == id {
			r.tenants[i].ValidUntil = time.Now()
		}
	}
}

func admin(tenantID string) context.Context {
	return tokencheck.WithCaller(context.Background(), tokencheck.Caller{ParticipantID: "ada", DisplayName: "Ada",
		Tenants: []tokencheck.Membership{{TenantID: tenantID, Role: tokencheck.RoleTenantAdmin}}})
}

func bundleOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(files[n])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const themeJSON = `{
  "schema": "office.theme.v1",
  "name": "Acme",
  "tokens": {
    "--db-spacing-fixed-md": "1rem",
    "--db-brand-origin-light-default": "#1b5e20",
    "--db-elevation-sm": "0 0 1px -1px rgba(0, 0, 0, 0.2), 0 0 4px 1px #0000001f",
    "--db-brand-on-origin-light-default": "#ffffff",
    "--db-font-family-sans": "\"Acme Sans\", Helvetica, sans-serif",
    "--db-border-radius-sm": "0.25rem"
  },
  "fonts": [
    {"family": "Acme Sans", "weight": 700, "file": "fonts/acme-bold.woff2"},
    {"family": "Acme Sans", "weight": 400, "file": "fonts/acme-regular.woff2"}
  ]
}`

// The CSS of a stored theme holds the accepted tokens, sorted by name, and the font faces, and
// nothing else of the bundle: not its name, not the file names of the archive.
const wantCSS = `/* office.theme.v1 */
@font-face {
  font-family: "Acme Sans";
  font-style: normal;
  font-weight: 400;
  font-display: swap;
  src: url("/assets/theme/HASH/fonts/acme-regular.woff2") format("woff2");
}
@font-face {
  font-family: "Acme Sans";
  font-style: normal;
  font-weight: 700;
  font-display: swap;
  src: url("/assets/theme/HASH/fonts/acme-bold.woff2") format("woff2");
}
:root {
  --db-border-radius-sm: 0.25rem;
  --db-brand-on-origin-light-default: #ffffff;
  --db-brand-origin-light-default: #1b5e20;
  --db-elevation-sm: 0 0 1px -1px rgba(0, 0, 0, 0.2), 0 0 4px 1px #0000001f;
  --db-font-family-sans: "Acme Sans", Helvetica, sans-serif;
  --db-spacing-fixed-md: 1rem;
}
`

func TestThemeReaderServesTheStoredTheme(t *testing.T) {
	ctx := context.Background()
	arch := memArchives{hub: &memArchive{files: map[string][]byte{}}}
	ros := &fakeRoster{tenants: []roster.Tenant{{ID: "acme", DisplayName: "Acme Corp"}, {ID: "globex", DisplayName: "Globex"}}}
	start := func() *tenant.Service {
		s, err := tenant.New(ctx, ros, arch)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	svc := start()
	var reader theme.Reader = svc

	if _, ok := reader.ForTenant("acme"); ok {
		t.Fatal("a tenant without a theme has a theme")
	}
	res, err := svc.SetTenantTheme(admin("acme"), &tenantv1.SetTenantThemeRequest{CommandId: "c1", TenantId: "acme",
		Bundle: bundleOf(t, map[string]string{"theme.json": themeJSON, "fonts/acme-regular.woff2": "wOF2regular", "fonts/acme-bold.woff2": "wOF2bold"})})
	if err != nil {
		t.Fatal(err)
	}

	check := func(label string, svc *tenant.Service) {
		t.Helper()
		got, ok := svc.ForTenant("acme")
		if !ok || got.TenantID != "acme" || got.DisplayName != "Acme Corp" || got.Name != "Acme" || got.Hash != res.GetHash() {
			t.Fatalf("%s: theme of the tenant: %+v, %v", label, got, ok)
		}
		css, err := got.CSS("/assets/theme/" + got.Hash + "/fonts/")
		if err != nil {
			t.Fatal(err)
		}
		if want := strings.ReplaceAll(wantCSS, "HASH", got.Hash); string(css) != want {
			t.Errorf("%s: style sheet:\n%s\nwant:\n%s", label, css, want)
		}
		if again, _ := got.CSS("/assets/theme/" + got.Hash + "/fonts/"); !bytes.Equal(again, css) {
			t.Errorf("%s: the style sheet is not the same twice", label)
		}
		for _, leak := range []string{"theme.json", "Acme Corp", "Acme\""} {
			if strings.Contains(strings.ReplaceAll(string(css), `"Acme Sans"`, ""), leak) {
				t.Errorf("%s: the style sheet holds %q", label, leak)
			}
		}
		if files := got.FontFiles(); !slices.Equal(files, []string{"acme-regular.woff2", "acme-bold.woff2"}) {
			t.Errorf("%s: font files %v", label, files)
		}
		if data, ok := got.FontFile("acme-regular.woff2"); !ok || string(data) != "wOF2regular" {
			t.Errorf("%s: font file: %q, %v", label, data, ok)
		}
		if _, ok := got.FontFile("../theme.json"); ok {
			t.Errorf("%s: a file that is no font", label)
		}
		byHash, ok := svc.ByHash(got.Hash)
		if !ok || byHash.TenantID != "" || byHash.DisplayName != "" || byHash.Hash != got.Hash {
			t.Errorf("%s: by hash: %+v, %v", label, byHash, ok)
		}
		if css2, _ := byHash.CSS("/assets/theme/" + got.Hash + "/fonts/"); !bytes.Equal(css2, css) {
			t.Errorf("%s: the style sheet by hash differs", label)
		}
		if _, ok := svc.ByHash(strings.Repeat("0", 32)); ok {
			t.Errorf("%s: a hash that no theme has", label)
		}
		if _, ok := svc.ForTenant("globex"); ok {
			t.Errorf("%s: the theme of another tenant", label)
		}
	}
	check("after the upload", svc)

	// A prefix that could break out of the url() is refused.
	got, _ := svc.ForTenant("acme")
	for _, bad := range []string{`/a"); x{`, "/a b/", "/a\n"} {
		if _, err := got.CSS(bad); err == nil {
			t.Errorf("prefix %q accepted", bad)
		}
	}

	// The theme is read again from the archive when the hub restarts.
	check("after a restart", start())

	// Another tenant with the same content shares the hash.
	if _, err := svc.SetTenantTheme(admin("globex"), &tenantv1.SetTenantThemeRequest{CommandId: "c2", TenantId: "globex",
		Bundle: bundleOf(t, map[string]string{"theme.json": themeJSON, "fonts/acme-regular.woff2": "wOF2regular", "fonts/acme-bold.woff2": "wOF2bold"})}); err != nil {
		t.Fatal(err)
	}
	if g, ok := svc.ForTenant("globex"); !ok || g.Hash != res.GetHash() || g.DisplayName != "Globex" {
		t.Errorf("theme of the second tenant: %+v, %v", g, ok)
	}

	// A theme that is removed is gone, with its files in the archive.
	if _, err := svc.RemoveTenantTheme(admin("globex"), &tenantv1.RemoveTenantThemeRequest{CommandId: "c3", TenantId: "globex"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := svc.ForTenant("globex"); ok {
		t.Error("theme after the removal")
	}
	if left := arch.hub.paths("system/themes/globex"); len(left) != 0 {
		t.Errorf("files of the removed theme: %v", left)
	}
	if _, ok := start().ForTenant("globex"); ok {
		t.Error("theme after the removal and a restart")
	}

	// Replacing a theme removes the fonts that the new one does not have.
	if _, err := svc.SetTenantTheme(admin("acme"), &tenantv1.SetTenantThemeRequest{CommandId: "c4", TenantId: "acme",
		Bundle: bundleOf(t, map[string]string{"theme.json": `{"schema":"office.theme.v1","name":"Plain","tokens":{"--db-border-radius-sm":"0"}}`})}); err != nil {
		t.Fatal(err)
	}
	if left := arch.hub.paths("system/themes/acme"); !slices.Equal(left, []string{"system/themes/acme/theme.json"}) {
		t.Errorf("files after the replacement: %v", left)
	}
	// The second tenant removed its theme and acme replaced it: nobody holds the old hash.
	if _, ok := svc.ByHash(res.GetHash()); ok {
		t.Error("the old hash still has a theme")
	}

	// A tenant that ended has no theme for a reader, and its hash serves nothing.
	ros.end("acme")
	if _, ok := svc.ForTenant("acme"); ok {
		t.Error("theme of an ended tenant")
	}
	plain, _ := start().ForTenant("acme")
	if plain.Hash != "" {
		t.Errorf("an ended tenant has a theme after a restart: %+v", plain)
	}
}

// A theme in the archive that breaks a check stops the start: the hub does not serve what it would
// not have accepted.
func TestThemeInTheArchiveThatBreaksACheckStopsTheStart(t *testing.T) {
	arch := memArchives{hub: &memArchive{files: map[string][]byte{
		"system/themes/acme/theme.json": []byte(`{"schema":"office.theme.v1","name":"Bad","tokens":{"--db-x":"url(//evil)"}}`),
	}}}
	if _, err := tenant.New(context.Background(), &fakeRoster{}, arch); err == nil {
		t.Fatal("the service started with a theme that breaks a check")
	}
}
