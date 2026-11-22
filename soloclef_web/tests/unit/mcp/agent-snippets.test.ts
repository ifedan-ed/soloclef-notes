import assert from "node:assert/strict";
import test from "node:test";

import { MCP_CLIENTS, type McpSnippetOptions } from "@/lib/mcp/clients";

// Run with: pnpm exec tsx --test tests/unit/mcp/agent-snippets.test.ts
//
// The remote setups Connect your agent shows with a freshly made key. The MCP
// server is Streamable HTTP at /mcp with the key as a Bearer header
// (soloclef_mcp_go/internal/httptransport), so each setup must say exactly
// that; a client that cannot parse it fails silently in the person's editor.

const options: McpSnippetOptions = {
	remoteUrl: "https://notes.example.org/mcp",
	apiKey: "sc_pat_abc123",
	baseUrl: "https://notes.example.org",
	serverCommand: "/opt/soloclef-mcp",
};

function remote(id: string): string {
	const client = MCP_CLIENTS.find((c) => c.id === id);
	assert.ok(client, `no ${id} client`);
	return client.remote.build(options);
}

test("Claude Code: one claude mcp add over http with the key as a Bearer header", () => {
	assert.equal(
		remote("claude-code"),
		'claude mcp add --transport http soloclef https://notes.example.org/mcp \\\n' +
			'  --header "Authorization: Bearer sc_pat_abc123"'
	);
});

test("Cursor: mcp.json with the url and the Bearer header", () => {
	assert.deepEqual(JSON.parse(remote("cursor")), {
		mcpServers: {
			soloclef: {
				url: "https://notes.example.org/mcp",
				headers: { Authorization: "Bearer sc_pat_abc123" },
			},
		},
	});
});

test("every remote setup carries the key and the address it was given", () => {
	for (const client of MCP_CLIENTS) {
		const built = client.remote.build(options);
		assert.match(built, /sc_pat_abc123/, client.id);
		assert.match(built, /https:\/\/notes\.example\.org\/mcp/, client.id);
	}
});
