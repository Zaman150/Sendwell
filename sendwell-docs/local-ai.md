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

Start with `qwen2.5:3b` (about 1.9 GB to download, about 2.5 GB of memory) and
set `AI_MODEL=qwen2.5:3b`. The default, `llama3.1`, is an 8-billion-parameter
model: it calls tools more reliably in the assistant, but on a CPU-only VPS
expect a reply draft to take tens of seconds.

Do not use `qwen2.5:1.5b`. It is fast, but in testing it tagged a Dutch reply
that asks for a call and the price as "not now" with every flag false, on a
second prompt answered with an intent that is not on the list, once answered
the Dutch reply in English, and given Sendwell's tools it called none of them.

Measured on an Apple M4 Pro forced onto the CPU with 4 threads, so a typical
VPS will be slower:

| Model | First call, including load | Tag a reply | Draft a reply | Answer quality |
|-------|------|------|------|------|
| `qwen2.5:1.5b` | 2.0 s | 0.3 s | 0.5 s | Not usable |

`qwen2.5:3b` and `llama3.2:3b` have not been measured yet. Before you choose,
time the model on the server that will run it:

```sh
scripts/sendwell/ai-bench.sh qwen2.5:3b http://localhost:11434
```

It needs only `curl` and `awk`, tags and drafts a reply to one Dutch message,
and prints wall time, tokens per second and load time. Read the answers too:
speed is no use if the tag is wrong.
