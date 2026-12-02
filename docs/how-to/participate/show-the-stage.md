# Show the stage

The stage shows the participants in its header and the meeting in two columns below. It puts the
minutes, the agents and the artifacts of the session first, because people talk on an audio channel.
The spoken sentences stay folded in the messages, so you can check what the ears heard.

- **Header:** every participant as a small sign with initials: round for a human, square for an
  agent. A red ring means captured, a yellow ring paused. A number on the sign is a raised hand,
  in the order the hands went up; the counter next to the signs shows how many are raised. A
  blue dot on an agent means it is working. Point at a sign, or move to it with the Tab key, to
  see the name, the capture status, the topic of the hand and what an agent does: "working",
  "working: fetch" with the kind or office tool it calls (never what it fetches or searches),
  "waiting", or "answered only in its own chat" when its reply reached nobody. Agents run with
  `office agent run`. A button leads to the session in the portal.
- **Left:** the artifact in focus, large, under a row of tabs. The row scrolls sideways when
  there are many tabs. The **minutes** are the first tab and in focus until someone focuses
  another artifact. Until there are minutes, the stage asks you to bring in an agent that takes
  them (see [Bring in an agent](../agents/index.md)). A green dot marks the tab in focus for
  the session. Click a tab to read that artifact in your own browser only: nobody else's view
  changes. If the session then focuses another artifact, its tab pulses; click it to follow the
  session again. Below is the artifact log, closed until you open it: who created, changed or
  focused which artifact.
- **Right:** three parts. **Needs attention** lists raised hands with their topics, replies of
  an agent that nobody heard and, on your own stage, guests who wait to join (see
  [Invite a guest](invite-a-guest.md)); it takes no space when there is nothing. **Agents** shows
  what each agent does. **Messages** is the conversation in the order it happened. Typed text is
  a line with the name of the writer. The sentences that people spoke between two typed lines
  are one row of small signs, one for each person who spoke. Click the row to read the sentences;
  click it again to fold them. The list scrolls on its own and follows new messages while you are
  at its end. If you scroll up to read, it keeps your place and shows **New messages**, which
  takes you back to the end. Under the list is the message box, if you have one (see below).

A guest in the meeting has the word "guest" on the sign. The card of the sign names the member
who admitted the guest.

On a narrow screen the parts stand in one column: minutes, needs attention, agents, messages.
The stage is dark or light, as your computer is set.

## Your own stage: read and type

`office meeting join` shows the meeting in your terminal, but not the content of the artifacts
(see [Follow the meeting in your terminal](follow-in-the-terminal.md)). For the stage, create a
link and open it yourself:

```sh
office stage link --session weekly
```

This stage knows who you are. Under the messages it has a message box. What you type there is a typed
remark of yours in the meeting, like `office say`. The meeting ends your turn for you, so an agent that waits for the end of a turn answers. Press Enter to send, and Shift+Enter for a new
line. You must be in the meeting to send.

The link works once and for a few minutes. After the first opening the address is useless, also
when it shows on a shared screen. The opened stage stays usable for 24 hours (`-stage-link-ttl` of
the hub). Do not hand this link on.

## A stage for a screen: read only

For a shared screen, or for people without a client, create a read-only link:

```sh
office stage link --read-only --session weekly
```

Open it in a browser and share the window in your meeting tool (Zoom, Teams, Meet, Jitsi). This
stage only shows: it has no message box and cannot send anything. The link works for 24 hours, for
this one session, and can be opened many times.

## What the stage leaves out

Sentences that are off the record are not shown. A hand stays raised until its participant speaks,
raises it again or leaves.
