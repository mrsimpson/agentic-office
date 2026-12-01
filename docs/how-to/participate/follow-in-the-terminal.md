# Follow the meeting in your terminal

Join with the name of the meeting, for example `weekly`:

```sh
office meeting join weekly
```

Your terminal now shows the meeting and stays open. Add `--mic` to speak
(see [Speak in a meeting](speak-in-a-meeting.md)).

## What you see

- **Transcript:** who said what. A sentence off the record shows as a placeholder.
- **People:** who is in the meeting and what each one does: `on air` (the microphone is on),
  `muted`, `no mic`, or, for an agent, the tool it works with. A flag with a number is a raised hand.
- **Needs attention:** raised hands, replies of an agent that nobody heard, and guests who wait.
- **Artifacts:** the minutes and what the meeting created. The arrow marks the one in focus on the
  stage. The view shows the names only: read the content on the stage
  (see [Show the stage](show-the-stage.md)).

On a small terminal the view shows only the transcript. Press `tab` to see the rest, and `tab`
again to come back.

## Keys

| Key | What it does |
|---|---|
| `m` | Mute yourself; `m` again unmutes. |
| `o` | Mark your last sentence off the record. |
| `j` | Copy the command that joins this meeting, for a colleague. |
| `g` | Copy an invitation link for one guest (see [Invite a guest to a meeting](invite-a-guest.md)). |
| `a` | Let a waiting guest in, or send the guest away. |
| `p` | Open the portal in your browser. |
| `l` | Leave the meeting. The view asks first. |
| `q` | Quit the view. The view asks first. You stay in the meeting. |
| arrows, page up, page down | Scroll the transcript. `end` returns to the newest sentence. |
| `?` | Show the keys. |

- `j` and `g` put the text into your clipboard and say so in the last line. Through SSH the text
  goes to the clipboard of your terminal, if the terminal allows that.
- After `q` you are still in the meeting, but your microphone is off. Run the join command again
  to get the view back, or leave with `office meeting leave`.

## Without the view

- `office meeting join weekly --no-view` joins and returns at once. Use it to keep the terminal
  for other commands.
- A script, a pipe or an agent never gets the view, an agent also not at a terminal (see [Read the log and act from a shell](read-the-log.md)).
- A guest gets no view: the client prints the guest's own sentences (see [Join a meeting as a guest](join-as-a-guest.md)).
