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

Use `qwen3:4b-instruct` (Apache-2.0, about 2.5 GB). In testing it tagged a
Dutch reply correctly on every flag, including the competitor it named, and
answered it in Dutch with two call times and the price. `granite3.3:2b`
(Apache-2.0, about 1.5 GB) is the smaller choice: just as good a draft, but it
missed the competitor.

Measured on an Apple M4 Pro forced onto the CPU with 4 threads, the same Dutch
reply each time. A typical VPS core is slower, so expect several times these
numbers:

| Model | Licence | First call, with load | Tag a reply | Draft a reply | Answers |
|---|---|---|---|---|---|
| `qwen3:4b-instruct` | Apache-2.0 | 6.1 s | 0.6 s | 2.0 s | All correct, Dutch |
| `granite3.3:2b` | Apache-2.0 | 4.1 s | 0.5 s | 2.3 s | Missed the competitor, Dutch |
| `qwen2.5:1.5b` | Apache-2.0 | 2.0 s | 0.3 s | 0.5 s | Wrong intent, English reply |

Avoid these:

- `qwen2.5:3b`: the Qwen Research License does not cover commercial use. The
  1.5B and 7B sizes of Qwen2.5 are Apache-2.0.
- `qwen3:4b` (the reasoning build): it writes its reasoning into the draft
  itself, even with reasoning switched off. Use `qwen3:4b-instruct`.
- `qwen2.5:1.5b`: fast but wrong.

The code default, `llama3.1`, is an 8-billion-parameter model under the Llama
3.1 Community License, which allows commercial use under conditions; it is slow
on a CPU-only VPS.

Two settings matter for any local model, and Sendwell sets both:

- **Reasoning off.** With the `ollama` provider Sendwell sends
  `reasoning_effort: "none"` on every call. A reasoning model otherwise thinks
  first; one tagging call took 39 seconds that way and under one second without.
- **Context length.** Ollama's default context is 4,096 tokens, and the
  assistant's and MCP's tool lists are larger. The Ollama sidecar starts
  with `OLLAMA_CONTEXT_LENGTH=16384`; a larger context uses more memory.

Sendwell waits up to five minutes for a local model, against 90 seconds for a
hosted one. Inside Docker Desktop on a Mac the sidecar ran at about 2 tokens a
second, far below the native speed above, so time the model on the server that
will run it:

```sh
scripts/sendwell/ai-bench.sh qwen3:4b-instruct http://localhost:11434
```

It needs only `curl` and `awk`, tags and drafts a reply to one Dutch message,
and prints wall time, tokens per second, load time and each answer. Read the
answers too: speed is no use if the tag is wrong.
