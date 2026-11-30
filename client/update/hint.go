package update

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/mrsimpson/agentic-office/client/update/control"
)

const (
	// hintEvery is the time between two successful checks.
	hintEvery = 24 * time.Hour
	// hintRetry is the time before a check that failed (or did not finish) is tried again.
	hintRetry = time.Hour
	// hintTimeout bounds one check on the network.
	hintTimeout = 4 * time.Second
)

// hintCache is the file of the last check.
type hintCache struct {
	Checked time.Time `json:"checked"`
	// Latest is the tag of the newest signed release that the last successful check saw.
	Latest string `json:"latest,omitempty"`
	// Failed is true for an attempt that did not finish with a signed answer.
	Failed bool `json:"failed,omitempty"`
	// Told is the tag that Hint has returned already. Hint names each tag once.
	Told string `json:"told,omitempty"`
}

// Hint implements control.Updater.
func (u *updater) Hint(ctx context.Context) string {
	if u.opts.CacheFile == "" || len(u.keys) == 0 || !isRelease(u.current) {
		return ""
	}
	var c hintCache
	if b, err := os.ReadFile(u.opts.CacheFile); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	wait := hintEvery
	if c.Failed {
		wait = hintRetry
	}
	if age := time.Since(c.Checked); !c.Checked.IsZero() && age >= 0 && age < wait {
		return u.tell(c, c.Latest)
	}
	// Write the attempt first. A command that ends before the check does, or a network that does
	// not answer, then costs one attempt an hour and not one for every command.
	c.Checked, c.Failed = time.Now(), true
	u.writeCache(c)
	ctx, cancel := context.WithTimeout(ctx, hintTimeout)
	defer cancel()
	p, err := u.Plan(ctx, control.PlanOptions{})
	if err != nil {
		return u.tell(c, c.Latest)
	}
	c.Checked, c.Failed, c.Latest = time.Now(), false, p.Target
	return u.tell(c, p.Target)
}

// tell returns tag if it is a release newer than the running client that Hint has not named yet,
// and remembers that it did.
func (u *updater) tell(c hintCache, tag string) string {
	if !isRelease(tag) || compare(tag, u.current) <= 0 || c.Told == tag {
		u.writeCache(c)
		return ""
	}
	c.Told = tag
	u.writeCache(c)
	return tag
}

func (u *updater) writeCache(c hintCache) {
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.opts.CacheFile), 0o700); err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(u.opts.CacheFile), ".update-check-*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), u.opts.CacheFile) != nil {
		os.Remove(tmp.Name())
	}
}
