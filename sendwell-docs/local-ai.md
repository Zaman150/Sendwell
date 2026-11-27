# Local AI (Ollama)

Every AI feature in Sendwell (inbox tagging, reply drafts, the assistant, AI
blocks in emails, research and the ideal customer draft) runs on one model
provider. With nothing configured, that provider is a local Ollama.

## Settings

| Variable | Default | What it does |
|----------|---------|--------------|
| `AI_PROVIDER` | `ollama` when no `AI_API_KEY` is set | `ollama`, `openai`, `anthropic`, `openrouter`, `groq` or `custom` |
| `AI_BASE_URL` | `http://localhost:11434/v1` for Ollama | Where the model answers; in Docker Compose, `http://ollama:11434/v1` |
| `AI_MODEL` | `llama3.1` for Ollama | The model to use |
| `AI_FALLBACK_PROVIDER` | none | A hosted model used when the primary fails |
| `AI_FALLBACK_API_KEY`, `AI_FALLBACK_MODEL`, `AI_FALLBACK_BASE_URL` | none | Its key, model and endpoint |

Upstream treated an unset `AI_PROVIDER` as OpenAI; Sendwell keeps that only
when an `AI_API_KEY` is set.

## Fallback

When the local model errors or cannot be reached, the same request is sent to
the fallback with the fallback's own model. A request that was cancelled, or
that is waiting for a person's approval, is never sent to the fallback.
Credits follow the primary: a local primary is not metered, so fallback calls
are not charged to the workspace either.

## Which model on a modest VPS

Check the licence first. A model is downloaded data, not code, but its licence
still decides whether a business may use it. `qwen2.5:3b` looks like the
obvious small model and is not one you can use: it is under the Qwen Research
License, which does not cover commercial use. The 1.5B and 7B sizes of
Qwen2.5 are Apache-2.0.

Small models whose licences allow commercial use:

| Model | Licence | Download | Notes |
|---|---|---|---|
| `qwen3:4b` | Apache-2.0 | about 2.5 GB | Strongest at Dutch of the three. It reasons before answering unless told not to, which costs time on a CPU |
| `phi4-mini` | MIT | about 2.5 GB | Weaker outside English |
| `granite3.3:2b` | Apache-2.0 | about 1.5 GB | Smallest and fastest |
| `qwen2.5:7b` | Apache-2.0 | about 4.7 GB | Better answers; slow on a CPU-only VPS |

None of these has been measured here yet. The default, `llama3.1`, is an
8-billion-parameter model under the Llama 3.1 Community License, which allows
commercial use under conditions; on a CPU-only VPS expect a reply draft to take
tens of seconds.

Do not use `qwen2.5:1.5b`. It is fast, but in testing it tagged a Dutch reply
that asks for a call and the price as "not now" with every flag false, on a
second prompt answered with an intent that is not on the list, once answered
the Dutch reply in English, and given Sendwell's tools it called none of them.

Measured on an Apple M4 Pro forced onto the CPU with 4 threads, so a typical
VPS will be slower:

| Model | First call, including load | Tag a reply | Draft a reply | Answer quality |
|-------|------|------|------|------|
| `qwen2.5:1.5b` | 2.0 s | 0.3 s | 0.5 s | Not usable |

Before you choose, time the model on the server that will run it:

```sh
scripts/sendwell/ai-bench.sh qwen3:4b http://localhost:11434
```

It needs only `curl` and `awk`, tags and drafts a reply to one Dutch message,
and prints wall time, tokens per second, load time and each answer. Read the
answers too: speed is no use if the tag is wrong.
