# Run an agent in a sandbox

The agent runner starts the harness inside a sandbox. The sandbox limits what the harness can
read, write and reach, whatever the agent tries. It is on by default. This page shows how to
install the tool that makes it, how to fix a harness that does not start in it, and how to turn
it off. For what it protects and what it does not, see
[What the sandbox protects](../../explanation/what-the-sandbox-protects.md).

## Install nono

The sandbox is the program [nono](https://github.com/nolabs-ai/nono). The office does not ship it.
It needs **exactly one version**, which every `office agent` command checks first. Without it, the
command ends with exit code 1 and tells you the version and where to get it.

1. Open the release page of that version: <https://github.com/nolabs-ai/nono/releases/tag/v0.82.0>.
2. Download the archive for your system, for example
   `nono-v0.82.0-aarch64-apple-darwin.tar.gz` for a Mac with Apple silicon, or
   `nono-v0.82.0-x86_64-unknown-linux-gnu.tar.gz` for Linux. Unpack it and put the file `nono` in a
   folder on your `PATH`, for example `~/.local/bin`.
3. Check it:

   ```sh
   nono --version      # nono 0.82.0
   ```

Windows works through the Windows Subsystem for Linux (WSL2): install nono inside it as for Linux.
There is no client for Windows itself. See [WSL2](#on-wsl2).

## Start the agent

Start it as always. The sandbox is on:

```sh
office agent run --session weekly --role-file minutes.md --harness kiro
```

At the start, the runner writes three lines to its log: that the harness runs in a sandbox, which
folders and files it may use, and which hosts it may reach. Everything else is denied, among it
your keys, your shell files and the folders of your other projects.

## When the harness cannot reach its model

The network is closed except for the hub, the model services that the runner knows (Kiro, Amazon Q
and Amazon Bedrock) and the hosts of the remote servers in `agent.mcp`. A harness with another
model fails at its first call. The log of the runner shows which host nono refused, for example
`host api.example.com:443 is not in the allowlist`. Add it to your user file:

```yaml
agent:
  sandbox-hosts:
    - api.example.com
    - "*.models.example"      # a "*" stands for one whole part of the name
```

Give a plain host name: no scheme, no port, no path. Every port of that host is open. The runner
refuses anything else before it starts anything.

## Which harness runs in the sandbox

| `--harness` | In the sandbox | What it may use of your home |
| --- | --- | --- |
| `kiro` | yes | reads its login and `~/.kiro`, writes only `~/.kiro/sessions` |
| `opencode` | version 1 only | nothing: a private home in the runtime folder |
| `claude` | no, only with `--sandbox off` | everything, with your rights |

**Kiro.** Before each start, the runner renews the login of Kiro once, outside the sandbox
(`kiro-cli chat --no-interactive --list-models`). Inside the sandbox, Kiro may read its login but not
write it. If the login has ended, the start fails with a message; the runner opens no login. Run
`kiro-cli login` and start again.

**opencode 1.** opencode 2 opens a random port on this computer, which the sandbox cannot allow, so
the runner refuses it. With opencode 1, the runner starts `opencode acp --port N` and opens only that
port. opencode gets a private home in the runtime folder: it reads neither your opencode settings
nor those of the project. Give it its configuration in `harness/opencode.yaml` in the configuration
folder of the client. The configuration of opencode 2 does not work with opencode 1. For example,
opencode with the models of Kiro through the
[openkiro plugin](https://github.com/mrsimpson/openkiro-plugin):

```yaml
version: 1.19.6
config:
  plugin: [/Users/ada/tools/openkiro-plugin]
  model: kiro/claude-sonnet-5-5
```

Then make the plugin readable and let opencode reach its hosts, in your user file:

```yaml
agent:
  sandbox-read: [/Users/ada/tools/openkiro-plugin]
  sandbox-hosts: [opencode.ai, models.opencode.ai, "oidc.*.amazonaws.com"]
```

The plugin is not part of the office. It must send its model calls through the proxy of the sandbox
(`HTTPS_PROXY`); the openkiro plugin does. A plugin that ignores the proxy cannot reach its model.

## When the harness needs a folder

The harness may use its working directory (`--cwd`) and the private folder of the runner, and the
folders of its kind in the table above. See
[What the sandbox protects](../../explanation/what-the-sandbox-protects.md) for what that means. To
give it more, name the folders:

```yaml
agent:
  sandbox-allow: [/Users/ada/projects/shared-notes]    # read and write
  sandbox-read: [/Users/ada/projects/reference]        # read only
```

Give full paths. A relative path is relative to the folder of the file, as in all configuration
files, and `~` is not expanded. A folder that does not exist is left out, and the runner warns
about it in its log.

## Find out what nono denied

nono prints what it denied when the harness ends, and the log of the runner keeps it. Look for
`Sandbox denial` and `Network denials were observed`. If the harness stops at its start without a
clear reason, ask nono about the path that you suspect:

```sh
nono why --path ~/some/folder --op read
```

## Turn the sandbox off

```sh
office agent run --sandbox off --session weekly --harness kiro
```

Or `agent.sandbox: off` in your configuration file. Then the harness has your rights. Only you can
decide this. A team agent definition cannot, and an agent that operates the office for you must
ask you first.

Put the settings for the sandbox (`agent.sandbox*`) in your user file or on the command line.

## On WSL2

If the runner warns `this is WSL2 with the kernel …, older than 6.7`, the network of the harness
is open. To close it, update the kernel from Windows and restart WSL2:

```sh
wsl --update
wsl --shutdown
```

## On Linux

If the runner warns `on Linux, nono cannot keep the harness from reading or changing files`, keep
two things outside the working directory of the agent: the definition of a team agent
(`agents/<id>.protected.yaml`) and the folder `.office` of the project file. Start the runner in
the folder that holds them and set `--cwd` to another folder. Why this is needed:
[What the sandbox protects](../../explanation/what-the-sandbox-protects.md).

## See also

- [What the sandbox protects](../../explanation/what-the-sandbox-protects.md)
- [Start the agent with the runner](start-with-the-runner.md), also for what the agent may do
- [Start an agent with a configuration file](configuration-file.md)
- All options: `office help agent run`
