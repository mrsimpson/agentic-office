# Invite a guest to a meeting

A **guest** is a person who takes part in one meeting and is no member of your tenant, for example
a supplier or a customer. A guest has no key and no account. You let the guest in, and you can
remove them at any time.

You need to be a human member who is in the running session. An agent cannot invite, admit or
remove a guest.

If the meeting is open in your terminal, press `g` to invite and `a` to admit
(see [Follow the meeting in your terminal](follow-in-the-terminal.md)). The commands below do the
same from a shell.

## Invite

```sh
office meeting invite --session weekly
```

The command prints an invitation link. Send it to one person.

- The link is for this one session.
- It works once. For a second guest, run the command again.
- It works for 24 hours at most. After the session ended it lets nobody in.

The guest needs only a browser. [Join a meeting as a guest](join-as-a-guest.md) is the page for
the guest; send it along.

## Admit

The guest opens the link in a browser and gives a name. Then the guest waits. Nobody enters
without you.

List who waits:

```sh
office meeting guests --session weekly
```

Each line has the ID of the guest, which starts with `guest:`, and the name that the guest gave.
Your stage shows the same under **Needs attention**.

Check the name. Then admit the guest by the ID:

```sh
office meeting admit guest:k3J9x2Lq0aZp --session weekly
```

Or send the guest away:

```sh
office meeting remove guest:k3J9x2Lq0aZp --session weekly
```

After the admission, the page of the guest shows the meeting. The guest continues there without
you: the guest types in the browser, or copies one command from the page and speaks with the
`office` client. The guest needs no second invitation and no second admission for the client.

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

## Find out more

- `office meeting invite --help`, `office meeting admit --help` and `office meeting remove --help`
  explain the commands.
- `office meeting guests --help` explains the list of the waiting room.
- [Join a meeting as a guest](join-as-a-guest.md) is the same way from the side of the guest.
- [Show the stage](show-the-stage.md) explains the stage and its links.
