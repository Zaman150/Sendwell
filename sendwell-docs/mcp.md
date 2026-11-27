# MCP server

Sendwell's MCP server (`POST /api/v1/mcp`, authenticated with an API key) gives
an AI client the same tools as the in-app assistant. Tools that send mail are
not available over MCP.

## Every write needs confirmation

A tool that changes data does not run on the first call. The answer says what
it would do, with its arguments, and carries a confirmation token. The client
shows that to the person, and only with their approval calls the same tool
again with the same arguments plus `"confirm": "<token>"`.

- The token is bound to the workspace, the credential, the tool and the exact
  arguments, so it cannot approve anything else.
- It is valid for 10 minutes and works once.
- A wrong, used or expired token returns a fresh confirmation request; nothing
  runs.
- Arguments are checked against the tool's schema first: a missing required
  field or an unknown one is refused before anyone is asked to approve.
- Read tools run straight away.

This uses ordinary tool calls only, so it works with any MCP client.

## Client list

The list of tools shows the read tools plus `find_tools` and `call_tool`.
`find_tools` searches every tool the key may use, and `call_tool` runs one by
name, so a client with a small context window is not handed all of them at
once.

## Using it with a local model (MCPHost)

[MCPHost](https://github.com/mark3labs/mcphost) (MIT) connects an Ollama model
to an MCP server. Create an API key on the API keys page, then write a config
file:

```json
{
  "mcpServers": {
    "sendwell": {
      "type": "remote",
      "url": "https://app.example.com/api/v1/mcp",
      "headers": ["Authorization: Bearer <your API key>"]
    }
  }
}
```

```sh
mcphost --config sendwell-mcp.json -m ollama:qwen3:4b-instruct
```

Keep the file private, since it holds the key. Do not run MCPHost with
`--debug` where others can see the output: it prints the key.

Start Ollama with `OLLAMA_CONTEXT_LENGTH=16384` (the Sendwell sidecar does): the
tool list alone is about 7,000 tokens, more than Ollama's 4,096-token default,
and a request that does not fit is refused before the model sees it.

Tested end to end with `qwen3:4b-instruct` against an installed instance: the
model found `update_contact_fields` with `find_tools`, ran it with
`call_tool`, reported Sendwell's confirmation request word for word, and on
"I approve" ran it again with the token; the contact changed. `granite3.3:2b`
found the tool but then stopped, and `qwen2.5:1.5b` never called one. The
confirmation flow was also tested with the official MCP client SDK: wrong
arguments are refused, a write without a token returns the confirmation
request, the token runs it once, and a reused token is refused.
