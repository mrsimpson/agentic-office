package contract

// Contract tests for the optional DB theme of the dev preview (office-hub preview -theme) and the
// guard that keeps design assets of the Deutsche Bahn out of the repository. No test depends on
// timing. The theme in these tests is a fake: a style sheet and a file that is no real font.

import (
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// repoRoot is the root of the checkout, as the other preview tests reach it.
var repoRoot = filepath.Join("..", "..")

// TestNoDesignAssetsInTheRepository: the repository holds no font file and no encrypted asset, and
// the style sheets that the stage and the portal embed have no @font-face. The DB theme and its
// fonts are DB design assets that must never be committed (scripts/ui-css, section "DB theme").
func TestNoDesignAssetsInTheRepository(t *testing.T) {
	t.Parallel()
	var files []string
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = repoRoot
	if out, err := cmd.Output(); err == nil {
		for _, f := range strings.Split(string(out), "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
	} else {
		// No git (a source archive): walk the folder, without what is not ours.
		skip := map[string]bool{"bin": true, "node_modules": true, "third_party": true, ".git": true}
		err := filepath.WalkDir(repoRoot, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && skip[d.Name()] {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				rel, _ := filepath.Rel(repoRoot, p)
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) == 0 {
		t.Fatal("found no files in the repository")
	}
	for _, f := range files {
		switch strings.ToLower(filepath.Ext(f)) {
		case ".woff2", ".woff", ".enc":
			if !strings.HasPrefix(f, "third_party/") {
				t.Errorf("%s is a font or an encrypted asset: design assets of the Deutsche Bahn must not be committed", f)
			}
		}
	}
	for _, f := range []string{"hub/stage/web/embed/base.css", "hub/portal/web/embed/base.css"} {
		css, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(css), "@font-face") {
			t.Errorf("%s has @font-face: the committed base ships no fonts", f)
		}
	}
}

// startPreview starts "office-hub preview" and returns its base address.
func startPreview(t *testing.T, args ...string) string {
	t.Helper()
	args = append([]string{"preview", "-addr", "127.0.0.1:0", "-src", repoRoot}, args...)
	p := contracttest.Start(t, "office-hub", previewEnv, args...)
	return p.WaitStderr(t, previewListening, 20*time.Second)
}

func previewGet(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

// fakeTheme makes a theme folder with a style sheet that links a font and a file that is no font.
func fakeTheme(t *testing.T) (dir, css string) {
	t.Helper()
	dir = t.TempDir()
	css = "/* fake theme */ @font-face{font-family:\"Fake\";src:url(\"fonts/x.woff2\") format(\"woff2\")} body{font-family:Fake}\n"
	if err := os.MkdirAll(filepath.Join(dir, "fonts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "base.css"), []byte(css), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fonts", "x.woff2"), []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, css
}

var baseLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"]*/base-[0-9a-f]{12}\.css)">`)

// TestPreviewWithoutThemeLinksNoFont: without -theme the preview is as it was: the base has no
// font, no font file is served and the pages send no policy at all (the real policy is the hub's).
func TestPreviewWithoutThemeLinksNoFont(t *testing.T) {
	t.Parallel()
	base := startPreview(t)
	for _, page := range []string{"/stage/weekly-planning", "/portal/t/acme/"} {
		res, html := previewGet(t, base+page)
		if csp := res.Header.Get("Content-Security-Policy"); csp != "" {
			t.Errorf("GET %s: policy %q, want none without -theme", page, csp)
		}
		m := baseLink.FindStringSubmatch(html)
		if m == nil {
			t.Fatalf("GET %s links no base style sheet", page)
		}
		if _, css := previewGet(t, base+m[1]); strings.Contains(css, "@font-face") || strings.Contains(css, "url(") {
			t.Errorf("%s has a font or an address, want neither", m[1])
		}
	}
	for _, p := range []string{"/stage/assets/fonts/x.woff2", "/portal/assets/fonts/x.woff2"} {
		if res, _ := previewGet(t, base+p); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s: status %d, want 404", p, res.StatusCode)
		}
	}
}

// TestPreviewServesTheTheme: with -theme the preview serves the base of the theme instead of the
// built-in one, serves its fonts below both asset folders, and its pages get the real policy of
// the page with font-src 'self' added and nothing else opened.
func TestPreviewServesTheTheme(t *testing.T) {
	t.Parallel()
	dir, css := fakeTheme(t)
	base := startPreview(t, "-theme", dir)
	for _, c := range []struct{ page, fonts, style string }{
		{"/stage/weekly-planning", "/stage/assets/fonts/x.woff2", "style-src 'self' 'unsafe-inline'"},
		{"/portal/t/acme/", "/portal/assets/fonts/x.woff2", "style-src 'self'"},
	} {
		res, html := previewGet(t, base+c.page)
		m := baseLink.FindStringSubmatch(html)
		if m == nil {
			t.Fatalf("GET %s links no base style sheet", c.page)
		}
		res2, got := previewGet(t, base+m[1])
		if res2.StatusCode != http.StatusOK || got != css || !strings.HasPrefix(res2.Header.Get("Content-Type"), "text/css") {
			t.Errorf("GET %s: status %d, content type %q, want the style sheet of the theme", m[1], res2.StatusCode, res2.Header.Get("Content-Type"))
		}
		csp := res.Header.Get("Content-Security-Policy")
		for _, want := range []string{"font-src 'self'", "default-src 'none'", c.style} {
			if !strings.Contains(csp, want) {
				t.Errorf("GET %s: policy %q lacks %q", c.page, csp, want)
			}
		}
		if strings.Contains(csp, "img-src") || strings.Contains(csp, "unsafe-eval") {
			t.Errorf("GET %s: policy %q opens more than fonts", c.page, csp)
		}
		fr, font := previewGet(t, base+c.fonts)
		if fr.StatusCode != http.StatusOK || fr.Header.Get("Content-Type") != "font/woff2" ||
			fr.Header.Get("X-Content-Type-Options") != "nosniff" || font != "not a font" {
			t.Errorf("GET %s: status %d, content type %q, nosniff %q", c.fonts, fr.StatusCode,
				fr.Header.Get("Content-Type"), fr.Header.Get("X-Content-Type-Options"))
		}
	}
	// The error page of the stage has its own policy; it gets the font too.
	if res, _ := previewGet(t, base+"/stage-error.html"); !strings.Contains(res.Header.Get("Content-Security-Policy"), "font-src 'self'") {
		t.Errorf("stage error page: policy %q lacks font-src 'self'", res.Header.Get("Content-Security-Policy"))
	}
	// The start page is no page of the product and gets no policy.
	if res, _ := previewGet(t, base+"/"); res.Header.Get("Content-Security-Policy") != "" {
		t.Errorf("start page: policy %q, want none", res.Header.Get("Content-Security-Policy"))
	}
	// Only files below fonts/ with a plain name are served.
	for _, p := range []string{"/stage/assets/fonts/missing.woff2", "/stage/assets/fonts/../base.css"} {
		if res, _ := previewGet(t, base+p); res.StatusCode == http.StatusOK {
			if _, body := previewGet(t, base+p); body == css {
				t.Errorf("GET %s served a file that is no font", p)
			}
		}
	}
}

// TestPreviewWritesTheTheme: "preview -out" with -theme writes the base and the fonts next to the
// pages, and the pages link them by their relative path.
func TestPreviewWritesTheTheme(t *testing.T) {
	t.Parallel()
	dir, css := fakeTheme(t)
	out := filepath.Join(t.TempDir(), "ui-preview-db")
	stdout, stderr, code := contracttest.Run(t, "office-hub", previewEnv, "preview", "-src", repoRoot, "-theme", dir, "-out", out)
	if code != 0 {
		t.Fatalf("office-hub preview -theme -out: exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, c := range []struct{ page, assets string }{{"stage-live.html", "stage/assets/"}, {"portal-sessions.html", "portal/assets/"}} {
		page := readPreviewFile(t, filepath.Join(out, c.page))
		m := regexp.MustCompile(`href="(` + regexp.QuoteMeta(c.assets) + `base-[0-9a-f]{12}\.css)"`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("%s links no base style sheet by its relative path", c.page)
		}
		if got := readPreviewFile(t, filepath.Join(out, filepath.FromSlash(m[1]))); got != css {
			t.Errorf("%s is not the style sheet of the theme", m[1])
		}
		if font := readPreviewFile(t, filepath.Join(out, filepath.FromSlash(c.assets), "fonts", "x.woff2")); font != "not a font" {
			t.Errorf("%sfonts/x.woff2 is not the font of the theme", c.assets)
		}
	}
}

// TestPreviewRefusesAThemeWithoutBase: a folder that holds no base.css is no theme.
func TestPreviewRefusesAThemeWithoutBase(t *testing.T) {
	t.Parallel()
	_, stderr, code := contracttest.Run(t, "office-hub", previewEnv, "preview", "-src", repoRoot, "-theme", t.TempDir(), "-out", filepath.Join(t.TempDir(), "x"))
	if code == 0 || !strings.Contains(stderr, "base.css") {
		t.Errorf("preview -theme with an empty folder: exit %d, stderr %q; want an error that names base.css", code, stderr)
	}
}
