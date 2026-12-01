# Try everything on one computer

If you would rather let an agent do this for you, see
[Let an agent run the office for you](../how-to/let-an-agent-run-the-office.md).

To get to know the office before you set up a hub, `scripts/try-local.sh` starts a hub and three
participants in containers: `root`, the system admin who runs the hub, Ada, a human and the tenant
admin of the tenant `trial`, and a bot, an agent. You need the repository
(`git clone`), `bash` and one of these container runtimes:

| Platform | Container runtime |
|---|---|
| Linux | Docker or Podman |
| macOS | Docker Desktop, Podman, or Apple's [`container`](https://github.com/apple/container) (Apple silicon, macOS 26) |
| Windows | Docker Desktop with WSL 2; run the script in a WSL 2 shell |

**Apple `container`, once:** containers find the hub by its DNS name, and `container` gives them
names only if you set a DNS domain. Add these lines to `~/.config/container/config.toml`, then run
`container system stop` and `container system start`:

```toml
[dns]
domain = "test"
```

Apple's `container` is fine for this tour, but its service can stop answering (see
[Troubleshooting](../how-to/troubleshooting.md)). Docker Desktop or Podman are more reliable on a Mac. A
port that `container` publishes listens on all network interfaces of your Mac, not only on
`localhost`.

**Start and try:**

```sh
scripts/try-local.sh up                              # prints the stage link; open it in a browser
scripts/try-local.sh as bot meeting join weekly      # an agent: joins and returns at once
scripts/try-local.sh as ada meeting join weekly      # a human: shows the meeting; leave it open
```

Ada's terminal now shows the meeting: the people, the transcript and the artifacts. Open a second
terminal for the next commands and watch the first one:

```sh
scripts/try-local.sh as ada say "Good morning, everyone"
scripts/try-local.sh as bot hand raise --topic "Budget"
scripts/try-local.sh tail bot                        # what the agent reads; stop with Ctrl+C
```

- `scripts/try-local.sh add grace human` adds a participant.
- `scripts/try-local.sh register me <public key> human` registers a client on your computer. That
  client then joins this hub: run `office hub add trial https://localhost:8740 --default` and
  compare the fingerprint with the log of the hub container (the script also leaves the
  certificate in `office-trial/hub.crt`). This is how you try your microphone (see [Join a meeting](../how-to/participate/index.md)).
- `scripts/try-local.sh down` removes everything again.

| Variable | Default | Meaning |
|---|---|---|
| `OFFICE_RUNTIME` | the first of `docker`, `podman`, `container` | Container runtime |
| `OFFICE_VERSION` | `latest` | Image tag, for example `0.0.3` |
| `OFFICE_PORT` | `8740` | Port of the hub on your computer |
| `OFFICE_TRIAL_DIR` | `./office-trial` | Where the script puts the certificate of the hub |

## Next

- [How-to guides](../how-to/index.md): set up a real hub and bring in your team.
- [Background](../explanation/index.md): how the wiki works, and what the note taker, the archivist and the curator do.
