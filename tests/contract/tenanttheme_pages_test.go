package contract

// Contract tests of the look of a tenant on the stage and in the portal (dec-tenant-theme): the
// pages link the theme of their tenant after the base style sheet, serve it and its fonts at an
// address that holds a hash and no tenant, allow fonts from their own origin and show the display
// name of the tenant. A page without a tenant, and a tenant without a theme, have the default
// theme that the operator names at start. The tests start the real office-hub, set themes through
// if-tenant-api and read the pages as a browser does. No test depends on timing.

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// pagesFont is the font file of the themes of these tests.
var pagesFont = fakeFont("pages")

// pagesTheme is a theme archive with a brand colour and its text colour, a radius and one font.
func pagesTheme(t *testing.T, name, brand string) []byte {
	t.Helper()
	tokens := map[string]string{
		"--db-brand-origin-light-default":    brand,
		"--db-brand-on-origin-light-default": "#ffffff",
		"--db-border-radius-sm":              "1rem",
	}
	return zipOf(t,
		zipEntry{name: "theme.json", data: themeJSON(t, name, tokens, regularFont("fonts/acme-regular.woff2"))},
		zipEntry{name: "fonts/acme-regular.woff2", data: pagesFont})
}

// pagesTenants are three tenants on one hub, each with a tenant admin. acme is "Acme"; the display
// name of the others is their ID in capitals.
type pagesTenants struct {
	srv           *contracttest.Hub
	ada, gus, ivy *contracttest.Actor // tenant admins of acme, globex and initech
}

func startPages(t *testing.T, args ...string) *pagesTenants {
	t.Helper()
	srv := contracttest.StartHub(t, nil, args...)
	p := &pagesTenants{srv: srv}
	p.ada = srv.Participant(t, "ada", "Ada", human)
	for _, id := range []string{"globex", "initech"} {
		u := srv.User(t, "u-"+id, "User of "+id, human)
		if err := createTenant(t, srv.Admin(t), id, "u-"+id); err != nil {
			t.Fatal(err)
		}
		a := srv.WithTenant(t, u.Key, id)
		if id == "globex" {
			p.gus = a
		} else {
			p.ivy = a
		}
	}
	return p
}

// themeHrefs returns the addresses of the style sheets of themes that a page links.
func themeHrefs(doc *html.Node) []string {
	var out []string
	for _, h := range linkedSheets(doc) {
		if strings.Contains(h, "/assets/theme/") {
			out = append(out, h)
		}
	}
	return out
}

// pageTheme checks the style sheets of a page and returns the address of its theme, or "" if the
// page links none. A theme comes after the base and before the style sheet of the page, so its
// tokens win over the base and the layout of the page wins over both.
func pageTheme(t *testing.T, doc *html.Node, prefix, own string) string {
	t.Helper()
	hrefs := linkedSheets(doc)
	th := themeHrefs(doc)
	switch len(th) {
	case 0:
		if len(hrefs) != 2 {
			t.Fatalf("page without a theme links %v, want the base and %s", hrefs, own)
		}
		return ""
	case 1:
		if len(hrefs) != 3 || hrefs[1] != th[0] || !strings.HasPrefix(hrefs[0], prefix+"base-") || !strings.HasPrefix(hrefs[2], prefix+own+"-") {
			t.Fatalf("style sheets %v, want the base, the theme, then %s", hrefs, own)
		}
		return th[0]
	}
	t.Fatalf("page links %d themes: %v", len(th), th)
	return ""
}

var themeAddress = regexp.MustCompile(`^/(stage|portal)/assets/theme/([0-9a-f]{32})/theme\.css$`)

// hashOf returns the hash in the address of a theme.
func hashOf(t *testing.T, href string) string {
	t.Helper()
	m := themeAddress.FindStringSubmatch(href)
	if m == nil {
		t.Fatalf("address %q is no address of a theme", href)
	}
	return m[2]
}

// tenantName returns the text of the element that shows the display name of the tenant, and fails
// if the page has not exactly one.
func tenantName(t *testing.T, doc *html.Node) string {
	t.Helper()
	els := findAll(doc, withAttr("data-tenant-name", ""))
	if len(els) != 1 {
		t.Fatalf("page shows the name of the tenant in %d elements, want 1", len(els))
	}
	if v, _ := attr(els[0], "data-tenant-name"); v != text(els[0]) {
		t.Errorf("data-tenant-name %q differs from the text %q", v, text(els[0]))
	}
	return text(els[0])
}

// checkThemeFiles reads the style sheet and the font at the address of a theme and checks the
// answers: status, type, caching, nosniff, a policy that allows nothing, the tokens and the font
// face with the font prefix of the block. It needs no token and no cookie.
func checkThemeFiles(t *testing.T, srv *contracttest.Hub, href, brand string) {
	t.Helper()
	prefix, _, _ := strings.Cut(strings.TrimPrefix(href, "/"), "/")
	hash := hashOf(t, href)
	hc := srv.HTTPClient(t)
	assertHeaders := func(what string, res *http.Response, ct string) {
		t.Helper()
		if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != ct {
			t.Errorf("GET %s: status %d, content type %q, want 200 %q", what, res.StatusCode, res.Header.Get("Content-Type"), ct)
		}
		cc := res.Header.Get("Cache-Control")
		if cc != "public, max-age=31536000, immutable" {
			t.Errorf("GET %s: Cache-Control %q", what, cc)
		}
		if res.Header.Get("X-Content-Type-Options") != "nosniff" || res.Header.Get("Content-Security-Policy") != "default-src 'none'" {
			t.Errorf("GET %s: nosniff %q, CSP %q", what, res.Header.Get("X-Content-Type-Options"), res.Header.Get("Content-Security-Policy"))
		}
		if len(res.Cookies()) != 0 {
			t.Errorf("GET %s sets a cookie", what)
		}
	}
	res, css := fetch(t, hc, srv.URL+href)
	assertHeaders(href, res, "text/css; charset=utf-8")
	fontURL := "/" + prefix + "/assets/theme/" + hash + "/fonts/acme-regular.woff2"
	for _, want := range []string{brand, "--db-brand-origin-light-default", "--db-border-radius-sm", "1rem", "@font-face", `url("` + fontURL + `")`} {
		if !strings.Contains(css, want) {
			t.Errorf("GET %s: the style sheet lacks %q:\n%s", href, want, css)
		}
	}
	res, font := fetch(t, hc, srv.URL+fontURL)
	assertHeaders(fontURL, res, "font/woff2")
	if font != string(pagesFont) {
		t.Errorf("GET %s: %d bytes that differ from the font that was uploaded", fontURL, len(font))
	}
	// Names that are no file of the theme, or that try to leave it, answer 404 and carry no data.
	// The server cleans ".." in an address and redirects; the client does not follow, so a test sees
	// that no such address answers with data.
	nofollow := srv.HTTPClient(t)
	nofollow.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	base := "/" + prefix + "/assets/theme/"
	for _, bad := range []string{
		hash + "/fonts/missing.woff2", hash + "/fonts/../theme.css", hash + "/fonts/%2e%2e/theme.css", hash + "/fonts/acme-regular.woff",
		hash + "/fonts/", hash + "/fonts", hash + "/theme.json", hash + "/other.css", hash + "/", hash, hash + "/fonts/.woff2",
		strings.ToUpper(hash) + "/theme.css", hash[:31] + "/theme.css", strings.Repeat("0", 32) + "/theme.css",
		"../base.css", "x/theme.css", "",
	} {
		res, body := fetch(t, nofollow, srv.URL+base+bad)
		if res.StatusCode == http.StatusOK || strings.Contains(body, brand) || (res.StatusCode != http.StatusNotFound && !strings.Contains(bad, "..")) {
			t.Errorf("GET %s%s: status %d, want 404 without data", base, bad, res.StatusCode)
		}
	}
	// A theme is read only.
	res2, err := hc.Post(srv.URL+href, "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	res2.Body.Close()
	if res2.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST %s: status %d, want 405", href, res2.StatusCode)
	}
}

// The stage shows the theme and the display name of the tenant of its stage link. The address of
// the theme holds a hash and no tenant, and answers without a token. A second tenant with another
// theme gets another address, and a tenant without a theme gets none (no default is set).
func TestStageAppliesTheTenantTheme(t *testing.T) {
	t.Parallel()
	p := startPages(t)
	if _, err := setTheme(t, p.ada, "acme", pagesTheme(t, "Acme", "#0a5c36")); err != nil {
		t.Fatal(err)
	}
	if _, err := setTheme(t, p.gus, "globex", pagesTheme(t, "Globex", "#7a1fa2")); err != nil {
		t.Fatal(err)
	}

	res, body := get(t, p.srv, stageLink(t, p.ada, "weekly"))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stage page: status %d", res.StatusCode)
	}
	doc := parseDoc(t, body)
	acme := pageTheme(t, doc, "/stage/assets/", "stage")
	if acme == "" {
		t.Fatal("the stage page of a tenant with a theme links no theme")
	}
	if strings.Contains(acme, "acme") || strings.Contains(acme, "Acme") {
		t.Errorf("the address of the theme %q holds the tenant", acme)
	}
	if got := tenantName(t, doc); got != "Acme" {
		t.Errorf("name of the tenant on the stage: %q, want Acme", got)
	}
	if csp := cspDirectives(res.Header.Get("Content-Security-Policy")); csp["font-src"] != "'self'" || csp["default-src"] != "'none'" {
		t.Errorf("stage CSP %v, want font-src 'self'", csp)
	}
	checkThemeFiles(t, p.srv, acme, "#0a5c36")

	// Another tenant, another theme and another name; the stage shows nothing of the first.
	res, body = get(t, p.srv, stageLink(t, p.gus, "weekly"))
	doc = parseDoc(t, body)
	globex := pageTheme(t, doc, "/stage/assets/", "stage")
	if globex == "" || globex == acme || tenantName(t, doc) != "GLOBEX" || strings.Contains(body, "Acme") {
		t.Errorf("stage of globex: theme %q (acme: %q), name %q", globex, acme, tenantName(t, doc))
	}
	checkThemeFiles(t, p.srv, globex, "#7a1fa2")

	// A tenant without a theme and no default theme: no theme link, but its name.
	res, body = get(t, p.srv, stageLink(t, p.ivy, "weekly"))
	doc = parseDoc(t, body)
	if th := pageTheme(t, doc, "/stage/assets/", "stage"); th != "" || tenantName(t, doc) != "INITECH" {
		t.Errorf("stage of a tenant without a theme: theme %q, name %q", th, tenantName(t, doc))
	}
	if res.StatusCode != http.StatusOK || cspDirectives(res.Header.Get("Content-Security-Policy"))["font-src"] != "'self'" {
		t.Errorf("stage of a tenant without a theme: status %d, CSP %q", res.StatusCode, res.Header.Get("Content-Security-Policy"))
	}

	// The error page shows no tenant and no theme (no default is set), and allows fonts too.
	res, body = get(t, p.srv, withToken(t, stageLink(t, p.ada, "weekly"), ""))
	doc = parseDoc(t, body)
	if res.StatusCode != http.StatusUnauthorized || pageTheme(t, doc, "/stage/assets/", "stage") != "" ||
		len(findAll(doc, withAttr("data-tenant-name", ""))) != 0 || strings.Contains(body, "Acme") {
		t.Errorf("error page: status %d, theme links %v", res.StatusCode, themeHrefs(doc))
	}
	if cspDirectives(res.Header.Get("Content-Security-Policy"))["font-src"] != "'self'" {
		t.Errorf("error page CSP %q lacks font-src 'self'", res.Header.Get("Content-Security-Policy"))
	}
}

// The portal shows the theme and the display name of the tenant of the page, after the membership
// check. The address of a theme answers without a login, and a user who is no member of a tenant
// sees nothing of its theme or name.
func TestPortalAppliesTheTenantTheme(t *testing.T) {
	t.Parallel()
	p := startPages(t)
	if _, err := setTheme(t, p.ada, "acme", pagesTheme(t, "Acme", "#0a5c36")); err != nil {
		t.Fatal(err)
	}
	if _, err := setTheme(t, p.gus, "globex", pagesTheme(t, "Globex", "#7a1fa2")); err != nil {
		t.Fatal(err)
	}

	b, res, doc := openPortal(t, p.srv, p.ada, "acme")
	if res.StatusCode != http.StatusOK || res.Request.URL.Path != "/portal/t/acme/" {
		t.Fatalf("wiki home: status %d at %s", res.StatusCode, res.Request.URL.Path)
	}
	acme := pageTheme(t, doc, "/portal/assets/", "portal")
	if acme == "" || strings.Contains(acme, "acme") {
		t.Fatalf("the wiki home of a tenant with a theme links %q", acme)
	}
	if got := tenantName(t, doc); got != "Acme" {
		t.Errorf("name of the tenant in the navigation: %q, want Acme", got)
	}
	// The link of the tenant keeps the ID, and no other element shows the ID as the name.
	if len(findAll(doc, withAttr("data-nav", "/portal/t/acme/sessions"))) != 1 {
		t.Errorf("the navigation does not link the sessions of acme by its ID")
	}
	if csp := cspDirectives(res.Header.Get("Content-Security-Policy")); csp["font-src"] != "'self'" || csp["style-src"] != "'self'" ||
		csp["default-src"] != "'none'" || csp["frame-ancestors"] != "'none'" || csp["script-src"] != "" {
		t.Errorf("portal CSP %q", res.Header.Get("Content-Security-Policy"))
	}
	checkThemeFiles(t, p.srv, acme, "#0a5c36")

	// Every page of the tenant has the theme, not only the home.
	res, body := fetch(t, b, p.srv.URL+"/portal/t/acme/sessions")
	if th := pageTheme(t, parseDoc(t, body), "/portal/assets/", "portal"); res.StatusCode != http.StatusOK || th != acme {
		t.Errorf("sessions page: status %d, theme %q, want %q", res.StatusCode, th, acme)
	}
	res, body = fetch(t, b, p.srv.URL+"/portal/t/acme/members")
	if th := pageTheme(t, parseDoc(t, body), "/portal/assets/", "portal"); res.StatusCode != http.StatusOK || th != acme {
		t.Errorf("members page: status %d, theme %q, want %q", res.StatusCode, th, acme)
	}

	// A member of globex sees the theme and name of globex, and for acme the page that does not
	// exist: no theme, no name.
	b2, _, doc2 := openPortal(t, p.srv, p.gus, "globex")
	globex := pageTheme(t, doc2, "/portal/assets/", "portal")
	if globex == "" || globex == acme || tenantName(t, doc2) != "GLOBEX" {
		t.Errorf("portal of globex: theme %q (acme: %q), name %q", globex, acme, tenantName(t, doc2))
	}
	checkThemeFiles(t, p.srv, globex, "#7a1fa2")
	res, body = fetch(t, b2, p.srv.URL+"/portal/t/acme/")
	if res.StatusCode != http.StatusNotFound || len(themeHrefs(parseDoc(t, body))) != 0 || strings.Contains(body, "Acme") ||
		strings.Contains(body, hashOf(t, acme)) {
		t.Errorf("a non-member opens acme: status %d, theme links %v", res.StatusCode, themeHrefs(parseDoc(t, body)))
	}

	// A tenant without a theme and no default theme links none, and still shows its name.
	_, _, doc3 := openPortal(t, p.srv, p.ivy, "initech")
	if th := pageTheme(t, doc3, "/portal/assets/", "portal"); th != "" || tenantName(t, doc3) != "INITECH" {
		t.Errorf("portal of a tenant without a theme: theme %q, name %q", th, tenantName(t, doc3))
	}

	// A page without a tenant has no tenant name and no theme (no default is set).
	_, res, doc4 := openPortal(t, p.srv, p.srv.Admin(t), "")
	if res.StatusCode != http.StatusOK || pageTheme(t, doc4, "/portal/assets/", "portal") != "" ||
		len(findAll(doc4, withAttr("data-tenant-name", ""))) != 0 {
		t.Errorf("start page of the system admin: status %d, theme links %v", res.StatusCode, themeHrefs(doc4))
	}
}

// A replaced theme has a new address on the pages, and the old address is gone. A removed theme
// leaves no link. The same holds for the stage and the portal.
func TestTenantThemeReplacedAndRemovedOnThePages(t *testing.T) {
	t.Parallel()
	p := startPages(t)
	link := stageLink(t, p.ada, "weekly")
	b, _, _ := openPortal(t, p.srv, p.ada, "acme")
	pages := func() (stage, portal string) {
		t.Helper()
		_, body := get(t, p.srv, link)
		stage = pageTheme(t, parseDoc(t, body), "/stage/assets/", "stage")
		_, body = fetch(t, b, p.srv.URL+"/portal/t/acme/")
		portal = pageTheme(t, parseDoc(t, body), "/portal/assets/", "portal")
		return stage, portal
	}
	if s, po := pages(); s != "" || po != "" {
		t.Fatalf("a tenant that never set a theme links %q and %q", s, po)
	}

	if _, err := setTheme(t, p.ada, "acme", pagesTheme(t, "One", "#0a5c36")); err != nil {
		t.Fatal(err)
	}
	s1, p1 := pages()
	if s1 == "" || p1 == "" || hashOf(t, s1) != hashOf(t, p1) {
		t.Fatalf("after the first theme: stage %q, portal %q", s1, p1)
	}
	if res, _ := fetch(t, p.srv.HTTPClient(t), p.srv.URL+s1); res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d", s1, res.StatusCode)
	}

	if _, err := setTheme(t, p.ada, "acme", pagesTheme(t, "Two", "#7a1fa2")); err != nil {
		t.Fatal(err)
	}
	s2, p2 := pages()
	if s2 == "" || s2 == s1 || hashOf(t, s2) != hashOf(t, p2) {
		t.Fatalf("after the replacement: stage %q (before %q), portal %q", s2, s1, p2)
	}
	hc := p.srv.HTTPClient(t)
	for _, old := range []string{s1, p1, "/portal/assets/theme/" + hashOf(t, s1) + "/fonts/acme-regular.woff2"} {
		if res, _ := fetch(t, hc, p.srv.URL+old); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s after the replacement: status %d, want 404", old, res.StatusCode)
		}
	}
	checkThemeFiles(t, p.srv, s2, "#7a1fa2")

	if err := removeTheme(t, p.ada, "acme"); err != nil {
		t.Fatal(err)
	}
	if s, po := pages(); s != "" || po != "" {
		t.Errorf("after the removal the pages link %q and %q", s, po)
	}
	if res, _ := fetch(t, hc, p.srv.URL+s2); res.StatusCode != http.StatusNotFound {
		t.Errorf("GET %s after the removal: status %d, want 404", s2, res.StatusCode)
	}
}

// The default theme that the operator names at start is the look of every page without a tenant
// and of every tenant without a theme. A tenant with a theme of its own keeps it. The address of
// the default theme answers like that of any theme.
func TestDefaultThemeOnThePages(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "default.zip")
	if err := os.WriteFile(file, pagesTheme(t, "House", "#003366"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := startPages(t, "-default-theme", file)
	if _, err := setTheme(t, p.ada, "acme", pagesTheme(t, "Acme", "#0a5c36")); err != nil {
		t.Fatal(err)
	}

	// A tenant without a theme: the default theme, and its own name.
	_, body := get(t, p.srv, stageLink(t, p.gus, "weekly"))
	doc := parseDoc(t, body)
	def := pageTheme(t, doc, "/stage/assets/", "stage")
	if def == "" || tenantName(t, doc) != "GLOBEX" {
		t.Fatalf("stage of a tenant without a theme: theme %q, name %q", def, tenantName(t, doc))
	}
	checkThemeFiles(t, p.srv, def, "#003366")
	_, _, pdoc := openPortal(t, p.srv, p.ivy, "initech")
	if th := pageTheme(t, pdoc, "/portal/assets/", "portal"); hashOf(t, th) != hashOf(t, def) || tenantName(t, pdoc) != "INITECH" {
		t.Errorf("portal of a tenant without a theme: theme %q, name %q, want the default %q", th, tenantName(t, pdoc), def)
	}

	// A tenant with a theme keeps it.
	_, _, pdoc = openPortal(t, p.srv, p.ada, "acme")
	if th := pageTheme(t, pdoc, "/portal/assets/", "portal"); th == "" || hashOf(t, th) == hashOf(t, def) {
		t.Errorf("portal of acme: theme %q, want its own and not the default %q", th, def)
	}

	// Pages without a tenant: the error pages, the page of a link that does not work, a page
	// without a login and the start page of a system admin.
	res, body := get(t, p.srv, withToken(t, stageLink(t, p.ada, "weekly"), ""))
	if th := pageTheme(t, parseDoc(t, body), "/stage/assets/", "stage"); res.StatusCode != http.StatusUnauthorized || hashOf(t, th) != hashOf(t, def) {
		t.Errorf("stage error page: status %d, theme %q", res.StatusCode, th)
	}
	for _, page := range []string{"/portal/login?code=opl_unknown", "/portal/", "/portal/admin/keys", "/portal/nothing"} {
		res, body := fetch(t, p.srv.HTTPClient(t), p.srv.URL+page)
		d := parseDoc(t, body)
		if th := pageTheme(t, d, "/portal/assets/", "portal"); res.StatusCode < 400 || hashOf(t, th) != hashOf(t, def) ||
			len(findAll(d, withAttr("data-tenant-name", ""))) != 0 {
			t.Errorf("GET %s: status %d, theme %q, want the default theme %q", page, res.StatusCode, th, def)
		}
	}
	_, res2, adoc := openPortal(t, p.srv, p.srv.Admin(t), "")
	if th := pageTheme(t, adoc, "/portal/assets/", "portal"); res2.StatusCode != http.StatusOK || hashOf(t, th) != hashOf(t, def) {
		t.Errorf("start page of the system admin: status %d, theme %q", res2.StatusCode, th)
	}
	// A page of a tenant that does not exist for the user also has the default theme only.
	b2, _, _ := openPortal(t, p.srv, p.gus, "globex")
	res3, body := fetch(t, b2, p.srv.URL+"/portal/t/acme/")
	if th := pageTheme(t, parseDoc(t, body), "/portal/assets/", "portal"); res3.StatusCode != http.StatusNotFound || hashOf(t, th) != hashOf(t, def) {
		t.Errorf("a non-member opens acme: status %d, theme %q, want the default %q", res3.StatusCode, th, def)
	}

	// The default theme stays when the tenant removes its own, and the tenant then uses it.
	if err := removeTheme(t, p.ada, "acme"); err != nil {
		t.Fatal(err)
	}
	_, _, pdoc = openPortal(t, p.srv, p.ada, "acme")
	if th := pageTheme(t, pdoc, "/portal/assets/", "portal"); hashOf(t, th) != hashOf(t, def) {
		t.Errorf("acme after it removed its theme links %q, want the default %q", th, def)
	}
}

// A default theme that fails a check, or that cannot be read, stops the hub with a message and
// writes nothing to the data directory.
func TestInvalidDefaultThemeStopsTheHub(t *testing.T) {
	t.Parallel()
	signing := filepath.Join(t.TempDir(), "signing.key")
	keygen(t, signing)
	pub := newKey(t)
	bad := zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Bad", map[string]string{"--db-x": "url(//evil)"})})
	noContrast := zipOf(t, zipEntry{name: "theme.json", data: themeJSON(t, "Pale", map[string]string{
		"--db-brand-origin-light-default": "#ffffff", "--db-brand-on-origin-light-default": "#fefefe"})})
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return f
	}
	for name, file := range map[string]string{
		"a value that is no token value":      write("bad.zip", bad),
		"a text that has too little contrast": write("pale.zip", noContrast),
		"a file that is no archive":           write("text.zip", []byte("not a zip")),
		"a file that does not exist":          filepath.Join(dir, "missing.zip"),
	} {
		t.Run(name, func(t *testing.T) {
			data := filepath.Join(t.TempDir(), "data")
			_, errOut, code := contracttest.Run(t, "office-hub", nil, "-addr", "127.0.0.1:0", "-data-dir", data,
				"-signing-key", signing, "-first-system-admin", "root="+auth.FormatPublicKey(auth.PublicKey(pub)), "-default-theme", file)
			if code == 0 || strings.Contains(errOut, "listening on") {
				t.Fatalf("hub started with a default theme that is not valid:\n%s", errOut)
			}
			if !strings.Contains(errOut, "-default-theme") || !strings.Contains(errOut, file) {
				t.Errorf("the message does not name the flag and the file:\n%s", errOut)
			}
			if _, err := os.Stat(data); !os.IsNotExist(err) {
				t.Errorf("the failed start wrote to the data directory")
			}
		})
	}
}
