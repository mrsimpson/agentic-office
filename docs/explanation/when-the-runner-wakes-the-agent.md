# When the runner wakes the agent

Waking a harness with a large model costs time and money. So you choose when the runner wakes
the agent, with `--wake`:

| `--wake` | The runner wakes the agent | You need |
| --- | --- | --- |
| `turn-end` (the default) | at each change of speaker: when someone else ends their turn | nothing |
| `llm` | when a **forwarding judge** says so, after each sentence of someone else | a general language model, for example a small one in Ollama, or your own program |
| `decision-model` | when a **decision model** says so, after each sentence of someone else | a key for a decision model, for example TypeSafe Jev or Cloudflare Clef |

The office ships no model; you bring it. A forwarding judge is the model or program to which the
runner forwards its question, for example a general language model; it answers with yes or no
and a reason. A decision model is a small model made for such questions; it answers with
probabilities.

**With `turn-end`**, the runner says at start that it does not notice a new topic within a
monologue.

**With `llm` or `decision-model`**, the runner asks the model after each sentence of someone
else. It wakes the agent when the model says that:

- someone addressed the agent, by name, by its role or by the context;
- what was said concerns the agent's role, so it should contribute now. This also works in the
  middle of a long monologue, for example when the speaker moves to a new topic;
- a topic or a block of topics has ended. The runner tells the agent so. What the agent does
  then, for example update the minutes, comes from its role.

What did not wake the agent stays and reaches it with the next wake-up, so it misses nothing.

**When the model fails**, the runner falls back to `turn-end`. A failure is an error, no answer
within `--decide-timeout` (default `10s`), or an answer the runner cannot read.

- After one failure, the runner does not wake the agent. The sentences wait until the speaker
  ends the turn.
- After three failures within five minutes, the runner works as with `turn-end` and says so
  once on its terminal. It then wakes the agent at each change of speaker, and asks the model
  again once after each change of speaker, at the next sentence. When the model answers again,
  the runner switches back and says so.

When you speak, the ears end your turn after a short silence: 1.8 seconds by default. Change it
with `office meeting join --turn-silence 2.5s`. Text that you type with `office say` does not end
your turn: run `office signal turn-end` when you are done.
