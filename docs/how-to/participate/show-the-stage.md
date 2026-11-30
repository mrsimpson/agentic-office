# Show the stage

The stage shows the participants in its header and the meeting in two columns below. It puts the
minutes, the bots and the artifacts of the session first, because people talk on an audio channel.
The transcript is there to check what the ears heard.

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
- **Right:** three parts. **Needs attention** lists raised hands with their topics and replies of
  an agent that nobody heard; it takes no space when there is nothing. **Bots** shows what each
  agent does and what agents said. The **transcript** is closed and shows the last sentence;
  open it to read the whole text. It scrolls on its own and follows new sentences while you are
  at its end. If you scroll up to read, it keeps your place and shows **New messages**, which
  takes you back to the end.

The stage only shows. It has no message box, because a stage link names no user.

On a narrow screen the parts stand in one column: minutes, needs attention, bots, transcript.

The stage is dark or light, as your computer is set. One person creates a link, opens it in a
browser and shares the window in your meeting tool (Zoom, Teams, Meet, Jitsi):

```sh
office stage link --session weekly
```

The link is read only and works for 24 hours (`-stage-link-ttl` of the hub), for this one session.
Sentences that are off the record are not shown. A hand stays raised until its participant speaks,
raises it again or leaves.
