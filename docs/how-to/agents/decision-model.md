# Bring a decision model

A decision model answers questions about the meeting with probabilities. The runner speaks its
API, the System One API, with `--wake decision-model`. Give the full URL of the endpoint with
`--decide-url`; the runner appends nothing. Give the model with `--decide-model` and the key in
`OFFICE_DECIDE_KEY`. The runner sends the key as a bearer token and never logs it.

**TypeSafe Jev.** The endpoint is `https://api.typesafe.ai/v1/systemone`; the models are
`jev-latest` and `jev-1.14.0`. Input costs $0.042 per million tokens; output is free.

```sh
export OFFICE_DECIDE_KEY=...   # your TypeSafe key
OFFICE_KEY="$CFG/agents/kiro/key.pem" office agent run --session weekly --role-file decisions.md \
  --wake decision-model --decide-url https://api.typesafe.ai/v1/systemone --decide-model jev-1.14.0 \
  -- kiro-cli acp
```

**Cloudflare Clef (Workers AI).** Cloudflare states that Clef is compatible with the Jev API. The
endpoint has your account ID in it; the models are `clef` and `clef-flash`. Input to Clef costs
$0.24 per million tokens.

```sh
export OFFICE_DECIDE_KEY=...   # a Cloudflare API token for Workers AI
OFFICE_KEY="$CFG/agents/kiro/key.pem" office agent run --session weekly --role-file decisions.md \
  --wake decision-model \
  --decide-url https://api.cloudflare.com/client/v4/accounts/<your account ID>/ai/run/@cf/cloudflare/clef \
  --decide-model clef -- kiro-cli acp
```

**OpenRouter** lists Jev too, but its chat endpoint does not take the parameters that
`--wake llm` needs. Use the System One endpoint with `--wake decision-model` instead.

The runner asks three questions: should the agent act now, has a topic ended, and whom did the
speaker address (a participant or nobody). A probability at or above `--decide-threshold`
(default `0.5`) counts as yes. Raise it if the agent wakes too often; lower it if it misses
questions. The runner prints the probabilities on its terminal, for example
`act 0.93, topic_closed 0.10, addressed kiro-bot (0.80)`.

## See also

[When the runner wakes the agent](../../explanation/when-the-runner-wakes-the-agent.md) explains the wake strategies.
