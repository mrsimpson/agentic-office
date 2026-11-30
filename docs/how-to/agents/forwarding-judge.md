# Bring a forwarding judge

The runner forwards a short request about the meeting to the forwarding judge, which answers
with JSON. Use `--wake llm` and connect it in one of two ways.

**A server with an OpenAI-compatible API.** It must support structured output with a JSON
schema (`response_format` of type `json_schema`). Give the base URL that ends in `/v1` with
`--decide-url` and the model name with `--decide-model`. The runner posts to
`<URL>/chat/completions`.

With [Ollama](https://ollama.com) on your computer:

```sh
ollama pull qwen3:4b
OFFICE_KEY="$CFG/agents/kiro/key.pem" office agent run --session weekly --role-file decisions.md \
  --wake llm --decide-url http://127.0.0.1:11434/v1 --decide-model qwen3:4b -- kiro-cli acp
```

With the llama.cpp server, which downloads the model from Hugging Face and serves it under the
name you give with `--alias` (run it in its own terminal):

```sh
llama-server -hf ggml-org/Qwen3-4B-GGUF --alias decide --port 8080
```

```sh
OFFICE_KEY="$CFG/agents/kiro/key.pem" office agent run --session weekly --role-file decisions.md \
  --wake llm --decide-url http://127.0.0.1:8080/v1 --decide-model decide -- kiro-cli acp
```

The models are examples. Any model works that the server can run with structured output; try a
small one first. If the server needs a key, put it into `OFFICE_DECIDE_KEY`. The runner sends it
as a bearer token and never logs it.

**Your own program.** Give a shell command with `--decide-cmd`, for example
`--wake llm --decide-cmd "python3 decide.py"`. The runner starts it once per check. It writes a
request as JSON to the program's standard input:

```json
{"session": "weekly",
 "agent": {"participant_id": "kiro-bot", "name": "Kiro", "kind": "agent"},
 "role": "You are Kiro, the decision keeper. …",
 "participants": [{"participant_id": "ada", "name": "Ada", "kind": "human"}],
 "context": [{"event_id": 38, "participant_id": "ada", "name": "Ada", "kind": "human", "text": "…"}],
 "new": [{"event_id": 42, "participant_id": "ada", "name": "Ada", "kind": "human", "text": "Kiro, what did we decide last week?"}],
 "turn_ended": false}
```

`new` are the sentences the agent has not got yet; the last one was just said. `context` are up
to 20 earlier sentences. `turn_ended` says whether the speaker has ended their turn. The program
writes the answer as JSON to its standard output:

```json
{"act": true, "addressed": "kiro-bot", "topic_closed": false, "reason": "Ada asked Kiro by name"}
```

`act` (wake the agent now) and `topic_closed` (a topic has ended) must be there. `addressed` and
`reason` may be empty. With a server, the runner sends the same request as the user message of a
chat completion, with temperature 0 and a strict JSON schema for the answer.

**How often the runner asks.** With `llm` or `decision-model`, the runner asks after each sentence of
another participant, and once more when that participant ends the turn. One check runs at a time:
sentences that come meanwhile wait, and the next check gets all of them. A check also runs while
the agent works; a wake-up then waits until the agent is free. The runner wakes the agent when the
answer says that the agent should act, or that a topic has closed.

**Where the model runs matters.** A forwarding judge or a decision model gets the text of the
meeting, as the agent's own model does. A hosted model sends this text to its provider. A local model keeps it on your
computer. Sentences off the record are never sent.

## See also

[When the runner wakes the agent](../../explanation/when-the-runner-wakes-the-agent.md) explains the wake strategies.
