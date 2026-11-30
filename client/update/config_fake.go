//go:build fakerelease

package update

// This file replaces config_release.go in the build with the tag fakerelease. That build is only
// for the contract tests of the update: they serve a release from a loopback address and sign it
// with a key of their own. The default build has no such hook.

import (
	"crypto/ed25519"
	"os"
	"strings"
)

func source() (base string, keys []ed25519.PublicKey, insecure bool) {
	return strings.TrimRight(os.Getenv("OFFICE_RELEASE_URL"), "/"),
		decodeKeys(strings.Split(os.Getenv("OFFICE_RELEASE_KEYS"), ",")), true
}

// currentVersion lets a test choose which version the client believes it is.
func currentVersion(v string) string {
	if o := os.Getenv("OFFICE_RELEASE_VERSION"); o != "" {
		return o
	}
	return v
}
