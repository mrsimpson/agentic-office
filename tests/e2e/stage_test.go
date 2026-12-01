//go:build e2e

package e2e

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// stage is the raw event stream of a stage page, as a browser receives it.
type stage struct {
	mu  sync.Mutex
	raw strings.Builder
	// hc is the browser: it keeps the cookie of a stage link with an identity. page is the HTML
	// of the page and base its address.
	hc   *http.Client
	page string
	base *url.URL
}

// openStage loads the stage page of a link and opens its event stream.
func openStage(t *testing.T, srv *contracttest.Hub, link string) *stage {
	t.Helper()
	hc := srv.HTTPClient(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	hc.Jar = jar
	res, err := hc.Get(link)
	if err != nil {
		t.Fatalf("stage page: %v", err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("stage page %s: status %d", link, res.StatusCode)
	}
	// A link with an identity redirects to the page without its code; the cookie stays in the jar.
	base := *res.Request.URL
	u := base
	u.RawPath = u.EscapedPath() + "/events"
	u.Path += "/events"
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	res, err = hc.Do(req)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("stage events: %v, %v", res, err)
	}
	s := &stage{hc: hc, page: string(page), base: &base}
	go func() {
		defer res.Body.Close()
		buf := make([]byte, 32*1024)
		for {
			n, err := res.Body.Read(buf)
			s.mu.Lock()
			s.raw.Write(buf[:n])
			s.mu.Unlock()
			if err == io.EOF || err != nil {
				return
			}
		}
	}()
	return s
}

// say types a message into the message box of the page, as its script does, and returns the
// status of the answer.
func (s *stage) say(t *testing.T, text string) int {
	t.Helper()
	m := regexp.MustCompile(`data-say="([^"]+)" data-csrf="([^"]+)"`).FindStringSubmatch(s.page)
	if m == nil {
		t.Fatal("the stage page has no message box")
	}
	to, err := s.base.Parse(m[1])
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.hc.PostForm(to.String(), url.Values{"text": {text}, "id": {coreapi.NewCommandID()}, "csrf": {m[2]}})
	if err != nil {
		t.Fatalf("send a message on the stage: %v", err)
	}
	res.Body.Close()
	return res.StatusCode
}

// waitFor waits until the stream contains every string of want.
func (s *stage) waitFor(t *testing.T, what string, want ...string) {
	t.Helper()
	deadline := time.Now().Add(patience)
	for {
		s.mu.Lock()
		raw := s.raw.String()
		s.mu.Unlock()
		missing := ""
		for _, w := range want {
			if !strings.Contains(raw, w) {
				missing = w
				break
			}
		}
		if missing == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("stage: no %s: %q is missing in the stream", what, missing)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
