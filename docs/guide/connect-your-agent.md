# Connect your agent

Soloclef runs an MCP server at `/mcp` on your server's address. AI agents
can use it to search and read your documents, add to them, and run the
academic searches.

Every agent connects with an API key: coding agents such as Claude Code,
Codex and Cursor, Claude Desktop, and other MCP clients such as Open WebUI.
The agent acts as you and can do what its key allows. A key made in Connect
your agent has all access.

## Connect an agent

1. Open your avatar menu and choose Connect your agent, or choose Connect
   your agent in Settings, API access.
2. Choose Create key. API access is off for a new account, and a key is
   refused until it is on, so while it is off the button reads Turn on and
   create key and does both. The key is shown only once.
3. Keep Remote selected and pick your agent's tab: Claude Code, Codex,
   OpenCode, Cursor, Claude Desktop, VS Code, Windsurf or Gemini CLI. Its
   setup already holds your new key; copy it and follow the steps.

You can also make a key in Settings, API access with Create API key, which
lets you name it, set an expiry and choose its access (all access, read only
or read and write, and which tools), and then choose Set up an agent. An
agent connected with a limited key is listed only the tools that key may use.

The key is sent as an `Authorization: Bearer` header. A client that can't
set that header can send it as `X-API-Key` instead.

In Claude Code, for example, the setup is one command:

```bash
claude mcp add --transport http soloclef https://notes.example.org/mcp \
  --header "Authorization: Bearer sc_pat_your_key_here"
```

Then `/mcp` in Claude Code lists soloclef as connected. In Cursor, add this
to `~/.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "soloclef": {
      "url": "https://notes.example.org/mcp",
      "headers": { "Authorization": "Bearer sc_pat_your_key_here" }
    }
  }
}
```

The key is checked when the agent connects. A mistyped, revoked or expired
key is refused at once, and so is every key while API access is off, so an
agent never shows as connected with a key that does not work.

For Open WebUI, add a tool server of type MCP with your server's address
followed by `/mcp`, bearer authentication, and the key. To give it only the
academic searches, filter it to
`soloclef_pubmed_search,soloclef_arxiv_search,soloclef_preprint_search`.

## What the agent can do

Every tool's name starts with `soloclef_`:

- Search and read: `soloclef_search_knowledge_base`,
  `soloclef_list_documents`, `soloclef_get_document`.
- Change documents: `soloclef_add_document` adds a note from text or
  Markdown. `soloclef_update_document` replaces a document's text and keeps
  its title. `soloclef_delete_document` deletes for good.
  `soloclef_upload_file` uploads a file from the machine the MCP server runs
  on, so with Remote it cannot reach files on your computer; send their text
  with `soloclef_add_document` instead. New documents are indexed in the
  background.
- Academic search: `soloclef_pubmed_search`, `soloclef_arxiv_search` and
  `soloclef_preprint_search` for medRxiv and bioRxiv. Each returns up to 30
  results, 10 by default, and adds nothing to your documents.

The agent works on your documents, not your notebooks: it can't ask a
notebook's chat or make Studio outputs. Documents it adds can be picked into
a notebook with Add sources. It can't read your mail.

Limits:

- Each call waits up to 180 seconds.
- Results are cut to 20,000 characters, and each search passage to 500.
- `soloclef_search_knowledge_base` returns up to 20 results, 5 by default.

When a call is refused, the agent is told why, for example that API access is
off.

To cut an agent off, delete its key. To cut off every agent at once, turn
off API and agent access.
