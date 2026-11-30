//go:build !fakerelease

package update

import "crypto/ed25519"

// The production client has its release source and its keys fixed in the code: no variable of the
// environment and no flag can point it elsewhere. The build for tests has its own file
// (config_fake.go).

// repository is the GitHub repository that publishes the releases.
const repository = "mrsimpson/agentic-office"

// pinnedKeys are the public keys that may sign a release, as base64 of the 32 bytes. More than one
// key allows a rotation: a client that carries both accepts a release that either signed.
// OPEN: the production key pair does not exist yet (issue #342). Until it does, the list is empty
// and "office update" refuses with ErrNoKeys.
var pinnedKeys = []string{}

func source() (base string, keys []ed25519.PublicKey, insecure bool) {
	return "https://github.com/" + repository + "/releases", decodeKeys(pinnedKeys), false
}

// currentVersion is the version that the update compares with.
func currentVersion(v string) string { return v }
