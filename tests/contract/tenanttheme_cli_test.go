package contract

// Contract tests of the CLI for the theme of a tenant (dec-tenant-theme): "office tenant-theme set",
// "show" and "remove" against a real hub. The hub makes all checks; the tests look at what the CLI
// sends, shows and returns as exit code. No test depends on timing.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// cliThemeFiles is the content of the theme of these tests: theme.json and one font.
func cliThemeFiles(t *testing.T, name string) (themeFile, font []byte) {
	t.Helper()
	return themeJSON(t, name, goodTokens(), regularFont("fonts/acme-regular.woff2")), fakeFont("cli")
}

// writeThemeFolder writes the folder of a theme and returns its path.
func writeThemeFolder(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	themeFile, font := cliThemeFiles(t, name)
	mustWrite(t, filepath.Join(dir, "theme.json"), themeFile)
	mustWrite(t, filepath.Join(dir, "fonts", "acme-regular.woff2"), font)
	return dir
}

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A tenant admin sets a theme from a folder and from a zip file, shows and removes it. A member
// may show it and nothing else. The folder, the zip file and the API give the same hash.
func TestTenantThemeCLI(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada, bob := m.user("ada", "Ada", "human"), m.user("bob", "Bob", "human")
	themeFile, font := cliThemeFiles(t, "Acme")
	zipFile := filepath.Join(t.TempDir(), "acme.zip")
	mustWrite(t, zipFile, zipOf(t, zipEntry{name: "theme.json", data: themeFile}, zipEntry{name: "fonts/acme-regular.woff2", data: font}))
	folder := writeThemeFolder(t, "Acme")

	// No theme yet.
	if v := bob.ok("tenant-theme", "show"); len(v) != 1 || v["hasTheme"] != false {
		t.Fatalf("show without a theme: %v", v)
	}
	out, _, code := bob.run("tenant-theme", "show")
	if code != 0 || !strings.Contains(out, "no theme") {
		t.Fatalf("show without a theme: exit %d %q", code, out)
	}

	// A member may not set or remove.
	bob.fails(1, "permission_denied", "tenant-theme", "set", folder)
	bob.fails(1, "permission_denied", "tenant-theme", "remove")
	if v := ada.ok("tenant-theme", "show"); v["hasTheme"] != false {
		t.Fatalf("a refused set changed the theme: %v", v)
	}

	// The folder.
	set := ada.ok("tenant-theme", "set", folder)
	hash, _ := set["hash"].(string)
	if set["name"] != "Acme" || set["tenantId"] != contracttest.DefaultTenant || len(hash) != 32 {
		t.Fatalf("set from a folder: %v", set)
	}
	out, _, code = ada.run("tenant-theme", "set", folder)
	if code != 0 || !strings.Contains(out, "Acme") || !strings.Contains(out, hash) || !strings.Contains(out, "reload") {
		t.Fatalf("set (text): exit %d %q", code, out)
	}

	// The same content as a zip file and through the API gives the same hash.
	if v := ada.ok("tenant-theme", "set", zipFile); v["hash"] != hash {
		t.Fatalf("zip file: hash %v, folder: %s", v["hash"], hash)
	}
	api, err := setTheme(t, ada.actorOf(t), contracttest.DefaultTenant, zipOf(t, zipEntry{name: "fonts/acme-regular.woff2", data: font}, zipEntry{name: "theme.json", data: themeFile}))
	if err != nil || api.GetHash() != hash {
		t.Fatalf("API: %v, %v; want hash %s", api, err, hash)
	}

	// Show, as a member too.
	for _, u := range []*officeUser{ada, bob} {
		v := u.ok("tenant-theme", "show")
		fonts, _ := v["fonts"].([]any)
		if v["hasTheme"] != true || v["name"] != "Acme" || v["hash"] != hash || v["tokens"] != float64(len(goodTokens())) || len(fonts) != 1 {
			t.Fatalf("show: %v", v)
		}
		if f, _ := fonts[0].(map[string]any); f["family"] != "Acme Sans" || f["file"] != "fonts/acme-regular.woff2" || f["weight"] != float64(400) {
			t.Fatalf("show, font: %v", fonts[0])
		}
	}
	out, _, code = bob.run("tenant-theme", "show")
	for _, want := range []string{"Acme", hash, "Acme Sans", "fonts/acme-regular.woff2"} {
		if code != 0 || !strings.Contains(out, want) {
			t.Fatalf("show (text) misses %q: exit %d %q", want, code, out)
		}
	}

	// Remove, also when there is no theme.
	for i := 0; i < 2; i++ {
		if v := ada.ok("tenant-theme", "remove"); v["removed"] != true {
			t.Fatalf("remove: %v", v)
		}
	}
	if v := bob.ok("tenant-theme", "show"); v["hasTheme"] != false {
		t.Fatalf("show after remove: %v", v)
	}
}

// The hub's refusals reach the user unchanged, and the CLI refuses a folder that holds more than a
// theme. Nothing is set by a refused call.
func TestTenantThemeCLIRefuses(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")

	failsWith := func(want string, args ...string) {
		t.Helper()
		out, errOut, code := ada.run(append([]string{"tenant-theme", "set"}, args...)...)
		if code == 0 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("set %v: want exit != 0 and %q on stderr, got exit %d, stdout %q, stderr %q", args, want, code, out, errOut)
		}
	}

	// A folder with an extra file, a folder with a symbolic link and a folder in the font folder.
	extra := writeThemeFolder(t, "Acme")
	mustWrite(t, filepath.Join(extra, "notes.txt"), []byte("x"))
	failsWith("notes.txt", extra)

	link := writeThemeFolder(t, "Acme")
	if err := os.Symlink(filepath.Join(link, "theme.json"), filepath.Join(link, "fonts", "other.woff2")); err != nil {
		t.Fatal(err)
	}
	failsWith("symbolic link", link)

	nested := writeThemeFolder(t, "Acme")
	mustWrite(t, filepath.Join(nested, "fonts", "sub", "a.woff2"), fakeFont("x"))
	failsWith("fonts/sub", nested)

	// The hub refuses: no theme.json, a font that theme.json does not name, a zip that is no theme.
	empty := t.TempDir()
	failsWith("invalid_argument", empty)
	unnamed := writeThemeFolder(t, "Acme")
	mustWrite(t, filepath.Join(unnamed, "fonts", "unused.woff2"), fakeFont("unused"))
	failsWith("invalid_argument", unnamed)
	notTheme := filepath.Join(t.TempDir(), "other.zip")
	mustWrite(t, notTheme, zipOf(t, zipEntry{name: "readme.txt", data: []byte("hello")}))
	failsWith("invalid_argument", notTheme)
	notZip := filepath.Join(t.TempDir(), "text.zip")
	mustWrite(t, notZip, []byte("this is not a zip archive"))
	failsWith("invalid_argument", notZip)
	failsWith("no such file", filepath.Join(t.TempDir(), "missing"))

	// The same refusal as --json: the Connect code of the hub.
	ada.fails(1, "invalid_argument", "tenant-theme", "set", empty)
	if v := ada.ok("tenant-theme", "show"); v["hasTheme"] != false {
		t.Fatalf("a refused set changed the theme: %v", v)
	}
	if _, _, code := ada.run("tenant-theme", "set"); code != 2 {
		t.Errorf("set without an argument: exit %d, want 2", code)
	}
}

// After "set" a page of the tenant links the style sheet of the theme, at an address that holds the
// hash that the command printed.
func TestTenantThemeCLIAppliesToThePages(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	hash, _ := ada.ok("tenant-theme", "set", writeThemeFolder(t, "Acme"))["hash"].(string)

	b, res, _ := openPortal(t, m.srv, ada.actorOf(t), contracttest.DefaultTenant)
	_, body := fetch(t, b, res.Request.URL.String())
	if want := "/portal/assets/theme/" + hash + "/theme.css"; !regexp.MustCompile(regexp.QuoteMeta(want)).MatchString(body) {
		t.Fatalf("the portal page does not link %s", want)
	}
}
