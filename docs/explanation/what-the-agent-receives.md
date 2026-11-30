# What the agent receives

At the start, the runner sends one prompt with all its instructions: the role, how the meeting
works, and how the agent takes part. The rules for taking part apply unless the role says
otherwise. For example, the agent answers directly when it is addressed and the turn has ended,
raises its hand before it joins in unasked, speaks only when it adds something new, and answers
in short sentences without Markdown.

When the runner wakes the agent, it sends data only: everything that others said since the last
time, oldest first, one sentence per line, with the event ID, the local time, the name, whether
the speaker is a human or an agent, and the text. Then it says whether the turn of the speaker
has ended. For example:

```text
New in the meeting "weekly" since my last message:

[41] 10:04:12 Ada (human): We start with the budget.
[42] 10:04:20 Ada (human): Bot, what did we decide last week?

The turn of Ada (human) has not ended yet.
The model of the runner estimates that the speaker addressed: bot.
```

- The agent never gets its own sentences, its own end of turn, or sentences that are off the
  record. A sentence that went off the record before it was sent is never sent. If it was
  sent already, the runner wakes the agent as soon as it is free and names the event
  (`Taken off the record afterwards: [38].`).
- One prompt runs at a time. While the agent works, what comes waits and goes out together in
  one prompt when the agent ends its turn. An end of turn without new sentences wakes nobody.
- With a model, the prompt also says whom the model estimates the speaker addressed, and that a
  block of topics has ended when the model estimates so. What the agent does then comes from its
  role, for example "After each block of topics, update the minutes."
- After the meeting ended, the last prompt carries what is left and asks the agent to finish the
  work of its role, for example the minutes, decisions or tasks, **without speaking**: the
  ended session takes no new sentences. It also asks the agent to go through what it kept in its
  own memory during the meeting and to bring what is worth keeping into the wiki.
