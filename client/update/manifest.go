package update

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mrsimpson/agentic-office/client/update/control"
)

// Names of the two files that the release pipeline signs and uploads next to the archives.
const (
	manifestName  = "release-manifest.json"
	signatureName = "release-manifest.json.sig"
)

// manifestFormat is the only format of the manifest that this client reads.
const manifestFormat = 1

// manifest is the signed file of a release. It names the tag and the SHA-256 of every archive, so
// that one signature ties each archive to the tag.
type manifest struct {
	Format int               `json:"format"`
	Tag    string            `json:"tag"`
	Assets map[string]string `json:"assets"`
}

var (
	tagPattern    = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// isRelease reports whether v is a release tag. Everything else ("dev", a Git description, a
// dirty build) is no release.
func isRelease(v string) bool { return tagPattern.MatchString(v) }

// compare returns -1, 0 or 1 for two release tags. Both must be release tags.
func compare(a, b string) int {
	pa, pb := parts(a), parts(b)
	for i := range pa {
		switch {
		case pa[i] < pb[i]:
			return -1
		case pa[i] > pb[i]:
			return 1
		}
	}
	return 0
}

func parts(v string) [3]int {
	var out [3]int
	for i, s := range strings.Split(strings.TrimPrefix(v, "v"), ".") {
		if i < 3 {
			out[i], _ = strconv.Atoi(s)
		}
	}
	return out
}

// verified checks the signature over the exact bytes of the manifest against every pinned key and
// parses the manifest only after that.
func verified(keys []ed25519.PublicKey, data, sig []byte) (manifest, error) {
	if len(keys) == 0 {
		return manifest{}, control.ErrNoKeys
	}
	ok := false
	if len(sig) == ed25519.SignatureSize {
		for _, k := range keys {
			if ed25519.Verify(k, data, sig) {
				ok = true
				break
			}
		}
	}
	if !ok {
		return manifest{}, control.ErrBadSignature
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return manifest{}, fmt.Errorf("%w: %v", control.ErrBadManifest, err)
	}
	if m.Format != manifestFormat {
		return manifest{}, fmt.Errorf("%w: format %d is not known to this client", control.ErrBadManifest, m.Format)
	}
	if !isRelease(m.Tag) {
		return manifest{}, fmt.Errorf("%w: %q is not a release tag", control.ErrBadManifest, m.Tag)
	}
	for name, sum := range m.Assets {
		if _, err := hex.DecodeString(sum); err != nil || !sha256Pattern.MatchString(sum) {
			return manifest{}, fmt.Errorf("%w: the checksum of %s is not a SHA-256", control.ErrBadManifest, name)
		}
	}
	return m, nil
}
