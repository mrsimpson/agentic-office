package control

import (
	"context"
	"errors"
)

// Options configure an Updater.
type Options struct {
	// Current is the version of the running client: a release tag such as "v1.2.3", or anything
	// else ("dev", a Git description) for a build that is not a release.
	Current string
	// Executable is the path of the binary that Apply replaces. Empty means the running binary.
	Executable string
	// CacheFile is the file in which Hint keeps the result of its last check. Empty means: Hint
	// never checks.
	CacheFile string
	// Logf receives status messages. Nil means no messages.
	Logf func(format string, args ...any)
}

// What a Plan proposes.
const (
	// ActionUpdate installs a newer release.
	ActionUpdate = "update"
	// ActionDowngrade installs an older release that the user named.
	ActionDowngrade = "downgrade"
	// ActionCurrent means that the running client is the release that was asked for.
	ActionCurrent = "up-to-date"
	// ActionAhead means that the running client is newer than the latest release. Nothing to do.
	ActionAhead = "ahead"
)

// PlanOptions say which release to look for.
type PlanOptions struct {
	// Version is the release tag to install. Empty means the latest release.
	Version string
}

// Plan is what an update would do. It holds only what the signature of the release covers, plus
// the addresses to get it. Planning changes nothing on this computer.
type Plan struct {
	// Current is the version of the running client.
	Current string `json:"current"`
	// CurrentIsRelease is false for a build that is no release ("dev", a Git description). Apply
	// refuses such a build unless ApplyOptions.Force is set.
	CurrentIsRelease bool `json:"current_is_release"`
	// Target is the tag of the release that the plan names.
	Target string `json:"target"`
	// Action is one of the Action constants.
	Action string `json:"action"`
	// Asset is the name of the archive for this operating system and architecture.
	Asset string `json:"asset"`
	// SHA256 is the checksum of the archive, from the signed manifest of the release.
	SHA256 string `json:"sha256"`
	// ArchiveURL is where Apply gets the archive.
	ArchiveURL string `json:"archive_url"`
	// NotesURL is the page of the release with its notes.
	NotesURL string `json:"notes_url"`
	// Executable is the binary that Apply replaces.
	Executable string `json:"executable"`
}

// ApplyOptions change what Apply allows.
type ApplyOptions struct {
	// Force allows to replace a binary that is not a release build ("dev" or a Git description).
	Force bool
}

// Result tells what Apply did.
type Result struct {
	// Installed is the tag that now runs.
	Installed string `json:"installed"`
	// Executable is the path of the new binary.
	Executable string `json:"executable"`
	// Previous is the path of the old binary, kept for a way back.
	Previous string `json:"previous"`
}

// Updater finds, checks and installs releases of the client.
type Updater interface {
	// Plan fetches the signed manifest of the latest release (or of opts.Version) and checks its
	// signature against the pinned release keys. Only then does it read the tag and the checksum
	// of the archive for this operating system and architecture. It changes nothing on this
	// computer. Errors: ErrNoKeys, ErrNoRelease, ErrBadSignature, ErrBadManifest, ErrNoAsset,
	// ErrFetch.
	Plan(ctx context.Context, opts PlanOptions) (Plan, error)

	// Apply installs the release of the plan, which must have the action ActionUpdate or
	// ActionDowngrade. It downloads the archive next to the binary and compares its checksum with
	// the plan before it unpacks anything. It unpacks the one file "office", runs it with
	// "version" and goes on only if it names the tag of the plan. Then it keeps the old binary as
	// a file with the suffix ".old" and replaces the binary by one rename. It never asks for more
	// rights. On every error the old binary stays in place. Errors: ErrNotRelease,
	// ErrNothingToDo, ErrChecksum, ErrBadArchive, ErrSelfCheck, ErrNotWritable, ErrFetch.
	Apply(ctx context.Context, plan Plan, opts ApplyOptions) (Result, error)

	// Hint returns the tag of a release that is newer than the running client, or "" if there is
	// none, nobody knows, or Hint has named this tag before. It names each tag once. It looks at the file of the last check first and asks the network
	// only if that check is older than a day (an attempt that failed counts for an hour). It
	// believes only a manifest with a good signature. It returns "" on every error, on a build
	// that is no release, and when Options.CacheFile is empty.
	Hint(ctx context.Context) string
}

// New returns an Updater for the options.
type New func(Options) Updater

// ErrNoKeys means that this client has no release key pinned, so it cannot check any release.
var ErrNoKeys = errors.New("this client has no release key pinned")

// ErrBadTag means that the version that the user asked for is not a release tag such as "v1.2.3".
var ErrBadTag = errors.New("not a release tag such as v1.2.3")

// ErrNoRelease means that the release or its signed manifest does not exist: an old release that
// was made before releases were signed, or a tag that does not exist.
var ErrNoRelease = errors.New("there is no signed release")

// ErrBadSignature means that no pinned release key made the signature of the manifest.
var ErrBadSignature = errors.New("the signature of the release is not valid")

// ErrBadManifest means that the signed manifest is not what this client expects.
var ErrBadManifest = errors.New("the manifest of the release is not valid")

// ErrNoAsset means that the release has no archive for this operating system and architecture.
var ErrNoAsset = errors.New("the release has no archive for this system")

// ErrFetch means that a file of the release could not be loaded. Trying again later may work.
var ErrFetch = errors.New("could not load the release")

// ErrNotRelease means that the running client is no release build, so it is not replaced
// without Force.
var ErrNotRelease = errors.New("this client is not a release build")

// ErrNothingToDo means that the plan has no update.
var ErrNothingToDo = errors.New("the plan has nothing to install")

// ErrChecksum means that the archive has not the checksum that the signed manifest names.
var ErrChecksum = errors.New("the archive does not match the signed checksum")

// ErrBadArchive means that the archive does not hold exactly the file "office".
var ErrBadArchive = errors.New("the archive does not hold exactly the file \"office\"")

// ErrSelfCheck means that the new binary did not report the tag of the plan.
var ErrSelfCheck = errors.New("the new binary did not report the expected version")

// ErrNotWritable means that the directory of the binary is not writable for this user.
var ErrNotWritable = errors.New("the directory of the binary is not writable")
