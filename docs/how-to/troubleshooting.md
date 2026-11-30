# Troubleshooting

Find the message in the left column. The right column says what to do.

| Problem | What to do |
|---|---|
| `certificate signed by unknown authority` or `certificate is not standards compliant` | The client lacks the certificate of the hub. Run `office hub add <name> <url>` and compare the fingerprint with the log of the hub. Check with `office config show` that the hub profile you expect is active and has a `ca-cert`. |
| `certificate is valid for …, not …` or `cannot validate certificate for …` | The name or address of the hub (the `hub` of the profile) is not in the certificate. Delete `tls.crt` and `tls.key` in the data directory of the hub and start it with this name in `-tls-hosts`. Then give the participants the new fingerprint and let them run `office hub add` again with the same profile name; it replaces the old certificate. |
| `hub profile "…" … is not defined` | The profile named by `--hub-profile`, `OFFICE_HUB_PROFILE` or `hub-profile` in a file does not exist. The message lists the known profiles; `office hub list` shows them too. Add it with `office hub add`. |
| The command reaches the wrong hub or tenant | `office config show` prints the active profile and the source of each value. A `hub`, `tenant` or `OFFICE_*` variable from a higher source overrides the profile, and a `.office/config.yaml` in the current folder can choose another profile. |
| `office hub add` says the fingerprint does not match | The hub presents another certificate than you expect. Do not continue until you know why: you may reach another hub, or someone sits between you and the hub. Compare with the fingerprint in the log of the hub. |
| `public key is not registered: ask an admin to register SHA256:…` | Send your public key to your admin (`office key show` prints it). Check with `office whoami`. |
| `no such session for you` | Only who took part in a session, who imported it, and the tenant admins read it. Join it first, or ask a tenant admin. Check the name with `office session list`. |
| `Portal link not valid` or `Session ended` in the portal | The link works once and for a few minutes, and the portal for one hour. Run `office portal link` again. `not a member of the tenant`: name your tenant with `--tenant`, or open the start page with `--tenant ""`. |
| `the document has changed since you read it` (`aborted`) | Someone changed the document first. Read it again with `office document get` and redo your change with the new version in `--base`. |
| `no audio recorder found` | Install `ffmpeg` (macOS) or `pulseaudio-utils` (Linux), or set `OFFICE_MIC_COMMAND` (see `office help ears`). |
| The model download fails | Check your network, or download the models elsewhere and set `OFFICE_MODEL_URL` to a mirror. |
| `SIGILL: illegal instruction` | A client built on another computer uses CPU features yours lacks. Use the pre-built client, or build with `WHISPER_NATIVE=OFF`. |
| `office: the harness stopped …` or `ACP session/new: …` | The harness ended or refused the session. Run its command alone (for example `opencode acp`) and read its error. Often it needs a login first: log in with the harness itself. |
| The agent never speaks | Read the runner's terminal. Does it wake the agent (`waking the agent with …`)? With `--wake turn-end` (the default), or after the model failed, it wakes the agent only when your turn ends: pause for a moment, or run `office signal turn-end` after typed text. Does the runner reject tools that the agent needs (`permission rejected`)? Allow them with `--allow`. |
| `the forwarding judge failed (…)` or `the decision model failed (…)` | The sentences wait for the end of the turn; after three failures the runner switches to `turn-end`. For `--wake llm`, check `--decide-url` (it ends in `/v1`), `--decide-model` and `OFFICE_DECIDE_KEY`, and that the server supports structured output with a JSON schema. For `--wake decision-model`, check the full URL of the endpoint, the model and the key. A slow model needs a larger `--decide-timeout`. |
| A command fails with `unavailable` after the hub restarted | The hub waits for the participants to fill in the events after its last write, for at most `-restore-wait` (10 seconds by default). Repeat the command: it is safe, nothing is stored twice. |
| `configuration file …, line N: unknown key …` | A typo in `config.yaml` or `.office/config.yaml`. The message names the file, the line and the key. `office help config` lists the keys. |
| `the trial is running already` | Run `scripts/try-local.sh down`, then `up` again. |
| `Apple's container needs a DNS domain` | Do the one-time setup in [Try everything on one computer](../tutorials/first-meeting-on-one-computer.md). |
| Apple's `container` hangs: `container exec`, `logs` or `system stop` do not return, or the port takes connections but answers nothing | Stop the `container` services with launchd, then start them again: `launchctl list \| awk '/com\.apple\.container\./ {print $3}' \| while read s; do launchctl bootout "gui/$(id -u)/$s"; done`, then `container system start`. If that does not help, restart the Mac. |
| `bind: address already in use` for port 8740 | Another hub runs, for example `office-trial-hub` from `scripts/try-local.sh`. Find it with `lsof -i :8740`; remove the trial with `scripts/try-local.sh down`. |
