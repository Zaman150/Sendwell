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
mcphost --config sendwell-mcp.json -m ollama:qwen2.5:3b
```

Keep the file private, since it holds the key. Do not run MCPHost with
`--debug` where others can see the output: it prints the key.

A small local model is the weak link here, not the server. In testing,
MCPHost connected and listed all 20 tools, but `qwen2.5:1.5b` never called
one. The confirmation flow itself was tested with the official MCP client SDK:
wrong arguments are refused, a write without a token returns the confirmation
request, the token runs it once, and a reused token is refused.
