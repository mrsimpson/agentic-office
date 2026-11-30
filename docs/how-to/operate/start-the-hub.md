# Start the hub with the binary

On the server. `CFG` is where the programs keep their files: `$XDG_CONFIG_HOME/agentic-office` if you set that
variable, else `~/.config/agentic-office` on Linux and
`~/Library/Application Support/agentic-office` on macOS. The first line sets it for all three:

```sh
CFG="${XDG_CONFIG_HOME:-$([ "$(uname)" = Darwin ] && echo "$HOME/Library/Application Support" || echo "$HOME/.config")}/agentic-office"
office-hub keygen ~/office-hub/signing.key           # once; keep the file safe and back it up
mkdir -p "$CFG/hub"
office-hub -signing-key ~/office-hub/signing.key -addr 0.0.0.0:8740 \
  -first-system-admin root=<your public key> -tls-hosts hub.example.org -public-url https://hub.example.org:8740
```

- The data of the hub lives in `$CFG/hub` (`-data-dir` changes it): the
  users and keys, the TLS certificate and the archive with all sessions and records.
- On the first start, the hub creates a self-signed TLS certificate for the names in
  `-tls-hosts`, in `tls.crt`. A start that fails writes nothing, so you can fix the flags and
  start again. If a later start names a host in `-tls-hosts` that the certificate misses, the hub
  does not start: delete `tls.crt` and `tls.key` to get a new certificate, and send the new
  fingerprint to the participants. To use your own certificate, see
  [Use your own certificate](own-certificate.md).
- `office-hub -h` lists every flag with its default and says what the hub keeps in its data
  directory: the certificate, the hub repository with the users, tenants and memberships, and one
  Git repository for each tenant. The hub needs the `git` command line tool.
- Participants can push changes to the artifacts with Git (see
  [Work on files in a local directory](../participate/local-files.md)). Three options set the
  size limits of a push. A push over a limit is refused:

  | Option | Default | Limit |
  |---|---|---|
  | `-git-max-push-mib` | 32 | Size of one push, in MiB |
  | `-git-max-file-kib` | 1024 | Size of one file, in KiB |
  | `-git-max-files` | 500 | Number of files that one push changes |

- The hub needs the `git` command line tool in its `PATH`. Git runs a hook program to check every
  push. This program is the hub binary itself: at start, the hub writes a small script that calls
  the binary at its real path. Do not move or delete the binary while the hub runs, and restart
  the hub after you replace it.
- `-first-system-admin` names the first system admin at the first start. The hub ignores it later.
  A system admin is never a member of a tenant: if you also work in a tenant, use a second user
  with another key.
- To keep the hub running, start it as a service of your system, for example with systemd or
  launchd.

## Next

[Give the participants the fingerprint](give-the-fingerprint.md), then [create a tenant and register the participants](create-a-tenant.md).
