# Get the software

You have two ways: download the pre-built programs, or build them from the source.

| Platform | `office` (client) | `office-hub` |
|---|---|---|
| macOS, Apple silicon | pre-built or built yourself | pre-built, built yourself or container image |
| Linux, x86-64 or ARM64 | pre-built or built yourself | pre-built, built yourself or container image |
| Windows | in WSL 2, as on Linux (the microphone in WSL is not tested) | in WSL 2, or the container image |

## Pre-built

Each release on GitHub has one archive per program and computer, each with a `.sha256` file:

| Computer | Client | Hub |
|---|---|---|
| macOS, Apple silicon | `office-darwin-arm64.tar.gz` | `office-hub-darwin-arm64.tar.gz` |
| Linux, x86-64 | `office-linux-amd64.tar.gz` | `office-hub-linux-amd64.tar.gz` |
| Linux, ARM64 | `office-linux-arm64.tar.gz` | `office-hub-linux-arm64.tar.gz` |

The hub archives exist from release `v0.0.4` on. Download the newest release, for example the
client for a Mac, and check it:

```sh
mkdir -p ~/bin && cd ~/bin
base=https://github.com/mrsimpson/agentic-office/releases/latest/download
curl -fsSLO $base/office-darwin-arm64.tar.gz
curl -fsSLO $base/office-darwin-arm64.tar.gz.sha256
shasum -a 256 -c office-darwin-arm64.tar.gz.sha256
tar -xzf office-darwin-arm64.tar.gz
./office version
```

Put the folder on your `PATH`, or call the programs with their full path. Notes:

- On macOS, a file that you download with a browser is in quarantine. `curl` avoids that; or run
  `xattr -d com.apple.quarantine office` once.
- On Linux, the programs need glibc 2.34 or newer. The client also needs `libstdc++6` and
  `libgomp1`, which most distributions install.
- The hub needs `git`, because its archive is a Git repository.
- The hub also exists as a container image, `ghcr.io/mrsimpson/agentic-office/office-hub`
  (see [Run a hub](operate/index.md)).

### Update the client

From the first signed release on, the client updates itself:

```sh
office update --check   # look only: says what an update would do
office update           # shows the plan, asks, then installs
```

The release pipeline signs a manifest with the tag and the SHA-256 of every client archive. The
client carries the public key and installs nothing that the signature does not cover. It checks
the archive against the signed checksum before it unpacks it, runs the new binary with `version`
and requires the new tag, and then replaces itself. The old binary stays next to it as
`office.old`: copy it back to go back. The command never uses `sudo`; if the folder of the binary is
not yours, it stops and changes nothing.

- It refuses a client that you built yourself (the version is `dev` or a Git description) unless
  you add `--force`, a downgrade unless you name the release (`--version v1.2.0`), and a call
  without a terminal unless you add `--yes`.
- On a terminal, other short commands print one line when a newer release exists. The client
  checks at most once a day, only a signed manifest counts, and every failure is silent. The check
  asks GitHub, which sees your address. Set `OFFICE_NO_UPDATE_CHECK=1` to switch it off. It never
  installs anything by itself.
- Releases from before the signing cannot update themselves. Install the first signed release
  by hand as above, and use `office update` from then on.
- Client processes that run during the update (the replicator, `office mcp`, `office agent run`)
  keep the old version until you restart them. Update between meetings.
- The hub is not updated by this command.

## Built yourself

You need Go 1.27 or newer, `make`, `git`, `cmake` and a C/C++ compiler.

macOS:

```sh
xcode-select --install                 # compiler, once
brew install go cmake ffmpeg           # ffmpeg records the microphone
git clone https://github.com/mrsimpson/agentic-office.git && cd agentic-office
make third_party/whisper.cpp whisper build
```

Linux (Debian or Ubuntu):

```sh
sudo apt install cmake g++ make git pulseaudio-utils    # Go from go.dev/dl if yours is older than 1.27
git clone https://github.com/mrsimpson/agentic-office.git && cd agentic-office
make third_party/whisper.cpp whisper build
```

The programs are then in `bin/office` and `bin/office-hub`. This build is optimised for the CPU of
your computer, and can stop with `SIGILL` (illegal instruction) on another CPU. To copy the client
to other computers, build it with `make whisper build WHISPER_NATIVE=OFF`: it needs x86-64 with
AVX2, or any ARMv8 CPU. The release binaries and the container images are built this way.

## Container images

Every release tag (`v1.2.3`) publishes two images for `linux/amd64` and `linux/arm64`:

| Image | Content |
|---|---|
| `ghcr.io/mrsimpson/agentic-office/office-hub` | The hub. Data, keys and the archive live in the volume `/data` |
| `ghcr.io/mrsimpson/agentic-office/office` | The client CLI and MCP server, for agents that run in containers |

The tags are the version (`1.2.3`), the minor version (`1.2`), `latest` and `sha-<commit>`. You can
build them yourself with `docker build --target hub .` or `docker build --target office .`.
