# soloclef_mcp_go

The MCP server agents connect to. Talks to the Soloclef Notes API over REST
only and holds no database of its own: every request carries the caller's own
API key, and the API decides what that key may do. Nearest `AGENTS.md` wins;
the root one owns organisation and TDD.

## The one rule that makes this safe

**The tool surface is published.** A client has these tool names, parameter
names and descriptions written in its configuration, and the documentation at
`soloclef_web/content/docs/connect-your-agent.mdx` names many of them. Renaming
or dropping one breaks a setup silently, with no error anyone sees.

The contract is this server and the API it calls (`soloclef_api`). The surface
is pinned, so that it moves only on purpose:

| Path | Role |
|------|------|
| `internal/toolmanifest/testdata/tools_list.json` | The whole `tools/list`. The specification, and the regression guard. |
| `internal/toolmanifest/testdata/argument_refusals.json` | The sentence each bad argument is refused with. |
| `internal/mcpserver/testdata/tool_results.json` | What each tool answers against a stand-in backend. |

Each of those is checked by a test that fails if this server's answer moves.
They are edited when the surface changes on purpose, in the same change as the
code and the documentation.

There is no scope argument and no selection. A caller's API key is its
account, and every tool reads and writes that account's data through the
Go API's user-keyed routes (`/api/v1/documents`, not a path with a scope id in
it).

## Layout

| Path | Role |
|------|------|
| `internal/orderedjson` | JSON with member order kept: indented JSON with non-ASCII text as it stands, values printed in Python literal notation (`None`, `True`, `'text'`, `3.0`), and lenient member readers for the renderers. Go's own encoder sorts members, escapes HTML and prints floats its own way, and each of those would show in a tool result. |
| `internal/toolschema` | One parameter declaration, from which both the published schema and the argument checking come. Refusals are written in pydantic's ValidationError format, including its 50-character cap on a printed value, because models read that format well. |
| `internal/restclient` | The authenticated REST transport and the one sentence each HTTP failure becomes. |
| `internal/callercredential` | The caller's API key for one request. |
| `internal/keycheck` | Asks the API whether a key works and what it may do (GET /pats/current: 200 with the key's scope, 401, 403), remembering the answer briefly. |
| `internal/keyscope` | The caller's key scope for one request, and which tools each of the API's tool groups opens: tools/list shows only those, and tools/call refuses the others. |
| `internal/httptransport` | The credential check (present, then judged by the API through keycheck before any message is answered), the health probe and CORS. |
| `internal/tooldefinition` | A declared tool, published through the SDK with the handler wrapped so a refusal is a text result. |
| `internal/mcpserver` | The composition root, the instructions, and the three receiving middlewares (unknown tool as a result, registration order, key scope). |

## Settings

The server reads `SOLOCLEF_MCP_API_KEY`, `SOLOCLEF_MCP_BASE_URL`,
`SOLOCLEF_MCP_API_PREFIX`, `SOLOCLEF_MCP_TIMEOUT_SECONDS`,
`SOLOCLEF_MCP_TRANSPORT` (`stdio` or `streamable-http`), `SOLOCLEF_MCP_HOST`
and `SOLOCLEF_MCP_PORT` (`internal/settings`), and sends
`X-Soloclef-Client: mcp`, which the API reads (`internal/gatedanalytics`).
An unset variable takes its default; a set one that does not parse stops the
server at start. One name each, no aliases.

## Commands

```bash
cd soloclef_mcp_go && go test ./...
cd soloclef_mcp_go && go vet ./... && gofmt -l .

# Every tool's name, title, description and schema, as a client is listed them.
cd soloclef_mcp_go && go run ./cmd/mcp dump-tools

# The offline check that the manifest is whole and each description routable.
cd soloclef_mcp_go && go run ./cmd/mcp selfcheck
```

## Do not

- Do not add, rename or drop a tool, a parameter or a description without the
  same change in the captures above and in `connect-your-agent.mdx`, in one
  change. `go run ./cmd/mcp dump-tools` prints what the capture should become;
  read the difference before writing it, because that difference is what every
  client will see.
- Do not let the SDK infer a schema from a Go type. `mcp.AddTool`'s generic form
  writes its own schema and its own refusals; both are part of the contract, so
  `Server.AddTool` is used with the schema this tree builds.
- Do not "simplify" the pinned formats. The value truncation in refusals, the
  lax integer that accepts `" 3 "` and `"2.0"` but not `"2.5"`, the empty
  failure body that yields no detail rather than the word `None`, and the query
  parameters kept in written order each look like a quirk, and each is tested
  because a client or a model depends on it.
- Do not verify a credential here. The backend is the one judge of an API key;
  a second verifier would be a second answer.
- Do not give this server a database, a cache server or a model. It has none of
  those, which keeps it a stateless door any number of copies can serve.
- Do not commit a fixture with an account's own text in it. This repository has a
  public copy; everything in `testdata` is synthetic and uses `example.invalid`.
