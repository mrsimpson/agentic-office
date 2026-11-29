package contract

// Contract tests of the theme of a tenant (dec-tenant-theme) through if-tenant-api: who sets,
// shows and removes it, what the hub accepts and rejects at upload, and that the theme survives a
// restart. The style sheet and the in-process reader (if-tenant-theme) are tested in hub/tenant.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

type zipEntry struct {
	name string
	data []byte
	mode fs.FileMode // 0: a regular file
}

// zipOf builds a zip archive. It keeps the names as they are, also a name that a careful tool
// would refuse.
func zipOf(t *testing.T, entries ...zipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fakeFont is not a font, but it starts with the signature of WOFF2, which is all the hub checks.
func fakeFont(tag string) []byte { return []byte("wOF2" + tag) }

func themeJSON(t *testing.T, name string, tokens map[string]string, fonts ...map[string]any) []byte {
	t.Helper()
	doc := map[string]any{"schema": "office.theme.v1", "name": name, "tokens": tokens}
	if len(fonts) > 0 {
		doc["fonts"] = fonts
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// goodTokens is a small theme: one pair of brand colours for the light page.
func goodTokens() map[string]string {
	return map[string]string{
		"--db-brand-origin-light-default":    "#1b5e20",
		"--db-brand-on-origin-light-default": "#ffffff",
	}
}

// dbLikeTokens has the shapes of the theme of the Deutsche Bahn (@db-ux/db-theme 7.3.1).
func dbLikeTokens() map[string]string {
	return map[string]string{
		"--db-brand-origin-light-default":                    "#ec0016",
		"--db-brand-on-origin-light-default":                 "#ffffff",
		"--db-brand-origin-dark-default":                     "#ec0016",
		"--db-brand-on-origin-dark-default":                  "#ffffff",
		"--db-brand-origin-base":                             "#ec0016",
		"--db-border-radius-sm":                              "0",
		"--db-border-radius-xs":                              "0.125rem",
		"--db-spacing-fixed-md":                              "1rem",
		"--db-opacity-md":                                    "0.68",
		"--db-base-icon-weight-regular-desktop-headline-3xl": "96",
		"--db-elevation-sm":                                  "0px 0px 1px -1px rgba(0, 0, 0, 0.2), 0px 0px 4px 1px rgba(0, 0, 0, 0.1215686275)",
		"--db-font-family-sans":                              `"DB Neo Screen Sans", Helvetica, Arial, sans-serif`,
		"--db-icon-default-font-family":                      `"db-default", icon-font-fallback`,
		"--db-typography-regular-desktop-body-lg":            `normal 1.25rem/1.4 "DB Neo Screen Sans", Helvetica, Arial, sans-serif`,
		"--db-transition-duration-fast":                      "0.15s",
		"--db-transition-straight-emotional":                 "0.3s cubic-bezier(0.27, 0.05, 0.4, 0.95)",
		"--db-transition-timing-show":                        "cubic-bezier(0.49, 0.1, 0.16, 1) normal both",
	}
}

func regularFont(file string) map[string]any {
	return map[string]any{"family": "Acme Sans", "weight": 400, "file": file}
}

func setTheme(t *testing.T, a *contracttest.Actor, tenant string, bundle []byte) (*tenantv1.SetTenantThemeResponse, error) {
	t.Helper()
	return a.Tenant.SetTenantTheme(testCtx(t), &tenantv1.SetTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: tenant, Bundle: bundle})
}

func getTheme(t *testing.T, a *contracttest.Actor, tenant string) (*tenantv1.GetTenantThemeResponse, error) {
	t.Helper()
	return a.Tenant.GetTenantTheme(testCtx(t), &tenantv1.GetTenantThemeRequest{TenantId: tenant})
}

func removeTheme(t *testing.T, a *contracttest.Actor, tenant string) error {
	t.Helper()
	_, err := a.Tenant.RemoveTenantTheme(testCtx(t), &tenantv1.RemoveTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: tenant})
	return err
}

// A tenant admin sets, replaces and removes the theme; every member shows it; others get the
// answer for a tenant that does not exist. The same content has the same hash.
func TestTenantThemeSetGetRemove(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human) // tenant admin of acme
	bob := srv.Participant(t, "bob", "Bob", human) // member
	eve := srv.User(t, "eve", "Eve", human)        // no member
	if err := createTeamAgent(t, ada, "acme", "minutes", "Minutes"); err != nil {
		t.Fatal(err)
	}

	res, err := getTheme(t, bob, "acme")
	if err != nil || res.GetHasTheme() {
		t.Fatalf("theme of a tenant without one: %v, %v", res, err)
	}

	font := fakeFont("regular")
	theme := themeJSON(t, "Acme", dbLikeTokens(), regularFont("fonts/acme-regular.woff2"))
	bundle := zipOf(t, zipEntry{name: "theme.json", data: theme}, zipEntry{name: "fonts/", mode: fs.ModeDir | 0o755},
		zipEntry{name: "fonts/acme-regular.woff2", data: font})

	wantCode(t, "set as a member", func() error { _, err := setTheme(t, bob, "acme", bundle); return err }(), connect.CodePermissionDenied)
	wantCode(t, "set as a user outside the tenant", func() error { _, err := setTheme(t, eve, "acme", bundle); return err }(), connect.CodeNotFound)
	wantCode(t, "set in a tenant that does not exist", func() error { _, err := setTheme(t, ada, "nowhere", bundle); return err }(), connect.CodeNotFound)
	_, err = ada.Tenant.SetTenantTheme(testCtx(t), &tenantv1.SetTenantThemeRequest{TenantId: "acme", Bundle: bundle})
	wantCode(t, "set without command_id", err, connect.CodeInvalidArgument)
	if res, err := getTheme(t, bob, "acme"); err != nil || res.GetHasTheme() {
		t.Fatalf("a refused set changed the theme: %v, %v", res, err)
	}

	req := &tenantv1.SetTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: "acme", Bundle: bundle}
	first, err := ada.Tenant.SetTenantTheme(testCtx(t), req)
	if err != nil || first.GetName() != "Acme" || len(first.GetHash()) != 32 {
		t.Fatalf("set: %v, %v", first, err)
	}
	if again, err := ada.Tenant.SetTenantTheme(testCtx(t), req); err != nil || again.GetHash() != first.GetHash() {
		t.Fatalf("repeated command: %v, %v", again, err)
	}
	other := &tenantv1.SetTenantThemeRequest{CommandId: req.GetCommandId(), TenantId: "acme", Bundle: zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Other", goodTokens())})}
	_, err = ada.Tenant.SetTenantTheme(testCtx(t), other)
	wantCode(t, "command_id reused for another bundle", err, connect.CodeAlreadyExists)

	got, err := getTheme(t, bob, "acme")
	if err != nil || !got.GetHasTheme() || got.GetName() != "Acme" || got.GetHash() != first.GetHash() {
		t.Fatalf("show as a member: %v, %v", got, err)
	}
	if len(got.GetTokens()) != len(dbLikeTokens()) || got.GetTokens()["--db-brand-origin-light-default"] != "#ec0016" {
		t.Errorf("tokens: %v", got.GetTokens())
	}
	if fs := got.GetFonts(); len(fs) != 1 || fs[0].GetFamily() != "Acme Sans" || fs[0].GetWeight() != 400 || fs[0].GetStyle() != "normal" || fs[0].GetFile() != "fonts/acme-regular.woff2" {
		t.Errorf("fonts: %v", fs)
	}
	_, err = getTheme(t, eve, "acme")
	wantCode(t, "show as a user outside the tenant", err, connect.CodeNotFound)
	_, err = getTheme(t, ada, "nowhere")
	wantCode(t, "show in a tenant that does not exist", err, connect.CodeNotFound)
	agent, _ := teamAgentOf(t, srv, ada, "minutes", "v1")
	_, err = agent.Tenant.GetTenantTheme(testCtx(t), &tenantv1.GetTenantThemeRequest{TenantId: "acme"})
	wantCode(t, "show as a team agent", err, connect.CodeNotFound)

	// The same content packed another way (other order, no directory entry, other command) has the same hash.
	repacked := zipOf(t, zipEntry{name: "fonts/acme-regular.woff2", data: font}, zipEntry{name: "theme.json", data: theme})
	if same, err := setTheme(t, ada, "acme", repacked); err != nil || same.GetHash() != first.GetHash() {
		t.Fatalf("the same content again: %v, %v (want hash %s)", same, err, first.GetHash())
	}
	// Another content has another hash, and replaces the theme and its fonts.
	replaced, err := setTheme(t, ada, "acme", zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Acme 2", goodTokens())}))
	if err != nil || replaced.GetHash() == first.GetHash() {
		t.Fatalf("replace: %v, %v", replaced, err)
	}
	got, err = getTheme(t, bob, "acme")
	if err != nil || got.GetName() != "Acme 2" || got.GetHash() != replaced.GetHash() || len(got.GetFonts()) != 0 || len(got.GetTokens()) != 2 {
		t.Fatalf("show after the replacement: %v, %v", got, err)
	}

	// The theme of one tenant is not the theme of another.
	gus := srv.User(t, "gus", "Gus", human)
	if err := createTenant(t, srv.Admin(t), "globex", "gus"); err != nil {
		t.Fatal(err)
	}
	if res, err := getTheme(t, gus, "globex"); err != nil || res.GetHasTheme() {
		t.Fatalf("theme of another tenant: %v, %v", res, err)
	}
	_, err = getTheme(t, gus, "acme")
	wantCode(t, "show the theme of another tenant", err, connect.CodeNotFound)

	_, err = bob.Tenant.RemoveTenantTheme(testCtx(t), &tenantv1.RemoveTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: "acme"})
	wantCode(t, "remove as a member", err, connect.CodePermissionDenied)
	if err := removeTheme(t, eve, "acme"); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("remove as a user outside the tenant: %v", err)
	}
	if err := removeTheme(t, ada, "acme"); err != nil {
		t.Fatal(err)
	}
	if res, err := getTheme(t, bob, "acme"); err != nil || res.GetHasTheme() || res.GetHash() != "" {
		t.Fatalf("show after the removal: %v, %v", res, err)
	}
	if err := removeTheme(t, ada, "acme"); err != nil {
		t.Fatalf("remove a tenant without a theme: %v", err)
	}
}

// A theme with a few tokens works, and so does a theme with the shapes of the theme of the DB.
func TestTenantThemeAcceptsSmallAndLargeThemes(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)

	if _, err := setTheme(t, ada, "acme", zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Small", map[string]string{"--db-border-radius-sm": "0"})})); err != nil {
		t.Fatalf("one token: %v", err)
	}
	if _, err := setTheme(t, ada, "acme", zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Small", goodTokens())})); err != nil {
		t.Fatalf("a pair of brand colours: %v", err)
	}
	// Many tokens, as the DB theme has: 1,100 spacing steps.
	many := dbLikeTokens()
	for i := 0; i < 1100; i++ {
		many[fmt.Sprintf("--db-spacing-step-%d", i)] = fmt.Sprintf("%d.5px", i)
	}
	if _, err := setTheme(t, ada, "acme", zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Large", many)})); err != nil {
		t.Fatalf("a large theme: %v", err)
	}
	if res, err := getTheme(t, ada, "acme"); err != nil || len(res.GetTokens()) != len(many) {
		t.Fatalf("show the large theme: %d tokens, %v", len(res.GetTokens()), err)
	}
}

// Every check rejects the upload with invalid_argument, names the check, and does not repeat what
// the uploader wrote. A rejected upload leaves the earlier theme as it was.
func TestTenantThemeRejectsBadBundles(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	ctx := testCtx(t)
	good, err := setTheme(t, ada, "acme", zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Good", goodTokens())}))
	if err != nil {
		t.Fatal(err)
	}

	theme := func(tokens map[string]string, fonts ...map[string]any) zipEntry {
		return zipEntry{name: "theme.json", data: themeJSON(t, "Bad", tokens, fonts...)}
	}
	with := func(k, v string) map[string]string { m := goodTokens(); m[k] = v; return m }
	pair := func(bg, fg string) map[string]string {
		return map[string]string{"--db-brand-origin-light-default": bg, "--db-brand-on-origin-light-default": fg}
	}
	var tooMany = map[string]string{}
	for i := 0; i < 2001; i++ {
		tooMany[fmt.Sprintf("--db-x%d", i)] = "1"
	}
	long := strings.TrimSuffix(strings.Repeat(`"Brand Sans Family Name", `, 8), ", ")
	secret := "evil.example"

	cases := []struct {
		name   string
		bundle []byte
		check  string // the check that the message names
	}{
		{"not a zip archive", []byte("this is not a zip archive"), "archive"},
		{"no theme.json", zipOf(t, zipEntry{name: "fonts/a.woff2", data: fakeFont("a")}), "theme-json"},
		{"path with ..", zipOf(t, theme(goodTokens()), zipEntry{name: "../evil.txt", data: []byte("x")}), "path"},
		{"absolute path", zipOf(t, theme(goodTokens()), zipEntry{name: "/etc/passwd", data: []byte("x")}), "path"},
		{"backslash in the path", zipOf(t, theme(goodTokens()), zipEntry{name: `fonts\a.woff2`, data: fakeFont("a")}), "path"},
		{"an entry that is not allowed", zipOf(t, theme(goodTokens()), zipEntry{name: "readme.txt", data: []byte("x")}), "entry"},
		{"a directory that is not fonts", zipOf(t, theme(goodTokens()), zipEntry{name: "other/", mode: fs.ModeDir | 0o755}), "entry"},
		{"a file in a subdirectory of fonts", zipOf(t, theme(goodTokens()), zipEntry{name: "fonts/x/a.woff2", data: fakeFont("a")}), "entry"},
		{"a symbolic link", zipOf(t, theme(goodTokens()), zipEntry{name: "fonts/a.woff2", data: []byte("theme.json"), mode: fs.ModeSymlink | 0o777}), "entry-type"},
		{"a duplicate entry", zipOf(t, theme(goodTokens()), theme(goodTokens())), "duplicate"},
		{"a font that is not woff2", zipOf(t, theme(goodTokens(), regularFont("fonts/a.woff2")), zipEntry{name: "fonts/a.woff2", data: []byte("OTTO not woff2")}), "font-format"},
		{"a font file that is missing", zipOf(t, theme(goodTokens(), regularFont("fonts/missing.woff2"))), "font-file"},
		{"a font file that no font names", zipOf(t, theme(goodTokens()), zipEntry{name: "fonts/a.woff2", data: fakeFont("a")}), "font-file"},
		{"a font file outside fonts", zipOf(t, theme(goodTokens(), regularFont("a.woff2")), zipEntry{name: "a.woff2", data: fakeFont("a")}), "entry"},
		{"a font family with a quote", zipOf(t, theme(goodTokens(), map[string]any{"family": `A"; x{}`, "weight": 400, "file": "fonts/a.woff2"}), zipEntry{name: "fonts/a.woff2", data: fakeFont("a")}), "font-family"},
		{"a font weight that is not a hundred", zipOf(t, theme(goodTokens(), map[string]any{"family": "A", "weight": 450, "file": "fonts/a.woff2"}), zipEntry{name: "fonts/a.woff2", data: fakeFont("a")}), "font-weight"},
		{"a font that is too large when unpacked", zipOf(t, theme(goodTokens(), regularFont("fonts/a.woff2")), zipEntry{name: "fonts/a.woff2", data: append(fakeFont(""), make([]byte, 3<<20)...)}), "size"},
		{"unknown field in theme.json", zipOf(t, zipEntry{name: "theme.json", data: []byte(`{"schema":"office.theme.v1","name":"Bad","tokens":{"--db-border-radius-sm":"0"},"css":"body{}"}`)}), "theme-json"},
		{"duplicate field in theme.json", zipOf(t, zipEntry{name: "theme.json", data: []byte(`{"schema":"office.theme.v1","name":"A","name":"B","tokens":{"--db-border-radius-sm":"0"}}`)}), "theme-json"},
		{"a field of the wrong type", zipOf(t, zipEntry{name: "theme.json", data: []byte(`{"schema":"office.theme.v1","name":"Bad","tokens":{"--db-border-radius-sm":0}}`)}), "theme-json"},
		{"wrong schema", zipOf(t, zipEntry{name: "theme.json", data: []byte(`{"schema":"office.theme.v2","name":"Bad","tokens":{"--db-border-radius-sm":"0"}}`)}), "schema"},
		{"a name with a tag", zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "<b>Bad</b>", goodTokens())}), "name"},
		{"no tokens", zipOf(t, theme(map[string]string{})), "tokens"},
		{"a token that is not --db-", zipOf(t, theme(with("--color", "#000000"))), "token-name"},
		{"a token name with a capital", zipOf(t, theme(with("--db-Radius", "0"))), "token-name"},
		{"a token name that breaks out", zipOf(t, theme(with("--db-a:b;}body{x", "0"))), "token-name"},
		{"a value with url(", zipOf(t, theme(with("--db-image", "url(https://"+secret+"/x.png)"))), "token-value"},
		{"a value with var(", zipOf(t, theme(with("--db-radius", "var(--db-other)"))), "token-value"},
		{"a value with calc(", zipOf(t, theme(with("--db-radius", "calc(1px + 2px)"))), "token-value"},
		{"a value with ;", zipOf(t, theme(with("--db-radius", "0; background: url(//"+secret+")"))), "token-value"},
		{"a value with }", zipOf(t, theme(with("--db-radius", "0} body{display:none"))), "token-value"},
		{"a value with a comment", zipOf(t, theme(with("--db-radius", "0/**/"))), "token-value"},
		{"a value with a backslash", zipOf(t, theme(with("--db-radius", `\30`))), "token-value"},
		{"a value with a newline", zipOf(t, theme(with("--db-radius", "0\n"))), "token-value"},
		{"a font name with a quote and a bracket", zipOf(t, theme(with("--db-font-family-sans", `"A"}, evil{`))), "token-value"},
		{"a shadow with a url", zipOf(t, theme(with("--db-elevation-sm", "0 0 1px url(//"+secret+")"))), "token-value"},
		{"a value that is too long", zipOf(t, theme(with("--db-font-family-sans", long))), "token-value"},
		{"more tokens than allowed", zipOf(t, theme(tooMany)), "tokens"},
		{"a half pair of brand colours", zipOf(t, theme(map[string]string{"--db-brand-origin-light-default": "#1b5e20"})), "contrast"},
		{"a half pair of brand colours, dark", zipOf(t, theme(map[string]string{"--db-brand-on-origin-dark-default": "#000000"})), "contrast"},
		{"too little contrast", zipOf(t, theme(pair("#777777", "#999999"))), "contrast"},
		{"too little contrast in the dark pair", zipOf(t, theme(map[string]string{"--db-brand-origin-dark-default": "#336633", "--db-brand-on-origin-dark-default": "#448844"})), "contrast"},
		{"a pair that is not opaque", zipOf(t, theme(pair("#000000", "#ffffff80"))), "contrast"},
		{"an archive that is too large", append(make([]byte, 0, 4<<20+1000), make([]byte, 4<<20+1000)...), "size"},
		{"an archive with too many entries", func() []byte {
			es := []zipEntry{theme(goodTokens())}
			for i := 0; i < 40; i++ {
				es = append(es, zipEntry{name: fmt.Sprintf("fonts/f%d.woff2", i), data: fakeFont("x")})
			}
			return zipOf(t, es...)
		}(), "entries"},
		{"entries that are too large together", func() []byte {
			// Zeros pack well, so the archive is small and the unpacked size is not.
			fonts := []map[string]any{}
			es := []zipEntry{}
			for i := 0; i < 5; i++ {
				file := fmt.Sprintf("fonts/f%d.woff2", i)
				fonts = append(fonts, map[string]any{"family": "A", "weight": 100 * (i + 1), "file": file})
				es = append(es, zipEntry{name: file, data: append(fakeFont(""), make([]byte, 1900<<10)...)})
			}
			return zipOf(t, append([]zipEntry{theme(goodTokens(), fonts...)}, es...)...)
		}(), "size"},
	}
	for _, c := range cases {
		_, err := ada.Tenant.SetTenantTheme(ctx, &tenantv1.SetTenantThemeRequest{CommandId: coreapi.NewCommandID(), TenantId: "acme", Bundle: c.bundle})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: want invalid_argument, got %v", c.name, err)
			continue
		}
		msg := err.Error()
		if !strings.Contains(msg, "theme check "+c.check+" failed") {
			t.Errorf("%s: the message does not name the check %q: %s", c.name, c.check, msg)
		}
		for _, leak := range []string{secret, "body{", "passwd", "evil.txt", "<b>"} {
			if strings.Contains(msg, leak) {
				t.Errorf("%s: the message repeats the upload (%q): %s", c.name, leak, msg)
			}
		}
	}
	// A token name that failed its check is not in the message, and one that passed is.
	_, err = setTheme(t, ada, "acme", zipOf(t, theme(with("--db-radius", "var(--x)"))))
	if err == nil || !strings.Contains(err.Error(), "--db-radius") || strings.Contains(err.Error(), "var(") {
		t.Errorf("message of a bad value: %v", err)
	}

	// An archive that is larger than the limit of the wire never reaches the check.
	_, err = setTheme(t, ada, "acme", make([]byte, 5<<20))
	wantCode(t, "an archive of 5 MiB", err, connect.CodeResourceExhausted)

	// Nothing that failed has changed the theme.
	if res, err := getTheme(t, ada, "acme"); err != nil || res.GetHash() != good.GetHash() || res.GetName() != "Good" {
		t.Fatalf("the theme after the rejected uploads: %v, %v", res, err)
	}
}

// The theme is still there after the hub restarts, with the same hash and the same fonts. A
// removed theme stays removed.
func TestTenantThemeSurvivesRestart(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bundle := zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Acme", dbLikeTokens(), regularFont("fonts/acme-regular.woff2"))},
		zipEntry{name: "fonts/acme-regular.woff2", data: fakeFont("regular")})
	set, err := setTheme(t, ada, "acme", bundle)
	if err != nil {
		t.Fatal(err)
	}
	if code, err := srv.Stop(5 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: %d, %v", code, err)
	}

	srv = contracttest.StartHubIn(t, srv.DataDir, srv.AdminKey, nil)
	ada = srv.WithKey(t, ada.Key)
	got, err := getTheme(t, ada, "acme")
	if err != nil || !got.GetHasTheme() || got.GetHash() != set.GetHash() || got.GetName() != "Acme" || len(got.GetFonts()) != 1 || len(got.GetTokens()) != len(dbLikeTokens()) {
		t.Fatalf("theme after the restart: %v, %v", got, err)
	}

	if err := removeTheme(t, ada, "acme"); err != nil {
		t.Fatal(err)
	}
	if code, err := srv.Stop(5 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: %d, %v", code, err)
	}
	srv = contracttest.StartHubIn(t, srv.DataDir, srv.AdminKey, nil)
	if got, err := getTheme(t, srv.WithKey(t, ada.Key), "acme"); err != nil || got.GetHasTheme() {
		t.Fatalf("theme after the removal and a restart: %v, %v", got, err)
	}
}
