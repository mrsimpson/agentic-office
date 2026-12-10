# What the sandbox protects

An agent runs in a harness, and a harness is a program with your rights. It can read your keys,
change your files and send what it finds anywhere. This page explains how the agent runner limits
that, why it uses two layers, and where the limits end. For the steps, see
[Run an agent in a sandbox](../how-to/agents/run-in-a-sandbox.md).

## Two layers

The first layer is a **rule**. The harness asks the runner before it uses a tool, and the runner
answers by a pattern of the tool's title. By default it allows the office tools and rejects
everything else. This layer decides what the agent may *do*. It is a policy, not a boundary:
whether a harness asks about its own tools differs by harness and by version, and the rule sees
only a title, not the path or the command inside. In a real run, a few calls of the harness (a
search, a read) never reached the rule.

The second layer is the **sandbox**. The operating system limits the harness process itself:
which files it may read and write, and which hosts it may reach. This layer does not depend on
what the harness asks. The limit holds for every program that the harness starts, and none of them
can loosen it. A second sandbox started inside the first one gets nothing more.

The rule says what the agent may do in its role. The sandbox says what it can reach at all. You
need both: the sandbox does not tell a harmless call from a harmful one inside the working
directory, and the rule cannot stop a program that never asks.

## What the harness may reach

- **Files:** its working directory, the private folder of the runner, the programs that it starts,
  and the few files that it needs to talk to the hub. Kiro also reads its login and settings in your
  real home; opencode gets a private home instead. Folders that you add are yours to choose.
- **Not its settings file.** The runner reads the file of the harness (`harness/<kind>.yaml`) in the
  configuration folder of the client. The harness never gets that folder, which also holds your key.
- **Network:** the hub, the model services that the runner knows, and the hosts that you name.
- **Not your keys.** The credentials, shell files and history of your user stay denied.

## What the agent cannot change

A harness that may write its working directory could try to change what the *next* start of the
runner reads. So two things stay out of its reach, also inside the working directory:

- files with `.protected.` in the name, among them the definition of a team agent, so an agent
  cannot rewrite its own role or its allowed tools;
- the folder `.office` of the project file, so it cannot switch the sandbox off or add a command
  for the next start.

The runner alone reads the project file. The office tools of the harness get what they need from
the runner and read no configuration file.

## Where the limits end

The sandbox is a boundary with known gaps. A user who turns it off, or who adds broad folders,
removes the protection.

- **The model credentials.** Kiro reads your own login in your real home, because that is how it
  reaches its model. So an agent can read it too, and send it through a host that the sandbox
  allows. The limit is on writing: the harness cannot change your settings, hooks or servers there
  (only `~/.kiro/sessions` is writable), so it cannot leave something that runs the next time you
  start Kiro yourself. The runner renews the login before the start, outside the sandbox.
- **Your other chats with Kiro.** Kiro reads `~/.kiro`, and with it the chats that you had with Kiro
  in other projects. An agent can read them and carry them into a meeting.
- **A plugin of opencode.** opencode reads its plugins where you keep them (`agent.sandbox-read`),
  and a plugin reads what it reads, for example the login of Kiro.
- **Claude Code** has no sandbox yet. It runs only with the sandbox off, with your rights.
- **The key of a personal agent.** The runner hands the harness the agent's key. A team agent gets
  a token that ends after a few minutes. A key does not end.
- **The open model services.** The hosts of Kiro, Amazon Q and Bedrock are open for every account
  at those services, not only yours. An agent could send data to an account of someone else.
- **Every port of a host.** A host that you name is open on all its ports.
- **The temporary folder.** It is readable and writable by default, so a harness can leave a file
  there for another program to find.
- **WSL2 with a kernel older than 6.7.** nono cannot force the network rules there. The files are
  protected, the network is open.
- **Linux.** The system cannot deny a file inside a folder that it grants. Protected names and the
  project folder are not protected there.

The architecture records the decision and its risks, for people who build the office:
[open the architecture](../architecture/).

## Why one version of nono

nono changes fast: its options and its profile format differ between versions, and it removes old
names. The office names one version, checks it before every start, and moves it in one change that
the tests of the sandbox cover. A newer version is refused as well. The price is that you install
exactly that version.
