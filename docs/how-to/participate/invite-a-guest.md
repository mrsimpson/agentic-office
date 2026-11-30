# Invite a guest to a meeting

A **guest** is a person who takes part in one meeting and is no member of your tenant, for example
a supplier or a customer. A guest has no key and no account. You let the guest in, and you can
remove them at any time.

You need to be a human member who is in the running session. An agent cannot invite, admit or
remove a guest.

## Invite

```sh
office meeting invite --session weekly
```

The command prints an invitation link. Send it to one person.

- The link is for this one session.
- It works once. For a second guest, run the command again.
- It works until the session ends, at most 24 hours.

## Admit

The guest opens the link and gives a name. Then the guest waits. Nobody enters without you.

Your stage shows who waits, under **Needs attention**: the name that the guest gave and the ID of
the guest, which starts with `guest:`. `office meeting join` opens your stage in the browser.

Check the name. Then admit the guest by the ID:

```sh
office meeting admit guest:k3J9x2Lq0aZp --session weekly
```

Or send the guest away:

```sh
office meeting remove guest:k3J9x2Lq0aZp --session weekly
```

After the guest joined, everyone sees on the stage that this participant is a guest, and that you
admitted them.

## Remove

The same command removes a guest who is in the meeting. It works at once: the guest cannot speak
or type any more, and the stage of the guest stops.

```sh
office meeting remove guest:k3J9x2Lq0aZp --session weekly
```

A guest who was sent away or removed needs a new invitation to come back.

## What a guest can do, and what not

In the meeting a guest speaks, types, raises a hand, and marks own sentences off the record. The
guest reads the meeting on the stage: the participants, the minutes, the transcript, and what the
agents say.

A guest reads nothing of your tenant:

- An artifact that this session created shows its content to the guest.
- Any other artifact that someone shows on the stage is a placeholder for the guest. The guest
  sees its path, not its content.
- A guest cannot read the log, the archive or the wiki, and cannot change an artifact, the minutes
  or the focus.
- A guest cannot release, hold, trim or delete the session.

A guest hears and reads everything that is said in the meeting. Mind what you and your agents say
and show while a guest is there.

## When the meeting ends

A session ends when its last human member leaves. So a guest never stays alone in a meeting, with
or without agents. After the end, the guest can do nothing in the session.

`office meeting leave` tells you when your leave ended the session. See
[Read the log and act from a shell](read-the-log.md).

## How the guest joins

The guest needs a client that speaks to the guest interface of the hub. The `office` client does
not have this guest mode yet: see
[issue 379](https://github.com/mrsimpson/agentic-office/issues/379). Until then, a guest cannot
join with `office meeting join`.

## Find out more

- `office meeting invite --help`, `office meeting admit --help` and `office meeting remove --help`
  explain the commands.
- [Show the stage](show-the-stage.md) explains the stage and its links.
