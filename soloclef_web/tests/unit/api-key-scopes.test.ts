import assert from "node:assert/strict";
import test from "node:test";

import {
	groupsFor,
	type KeyTool,
	scopeIsComplete,
	scopeSummary,
	scopeToSend,
} from "@/features/api-key-scopes/lib/scopes";

// Run with: pnpm exec tsx --test tests/unit/api-key-scopes.test.ts

test("a read-only key is offered no group that changes documents", () => {
	assert.ok(!groupsFor("read").some((group) => group.tool === "documents_write"));
	assert.ok(groupsFor("write").some((group) => group.tool === "documents_write"));
	assert.deepEqual(groupsFor("all"), []);
});

test("a create sends only the groups that fit the level, in page order", () => {
	const chosen = new Set<KeyTool>(["documents_write", "pubmed", "notes_search"]);
	assert.deepEqual(scopeToSend("read", chosen), {
		access: "read",
		tools: ["notes_search", "pubmed"],
	});
	assert.deepEqual(scopeToSend("write", chosen), {
		access: "write",
		tools: ["notes_search", "pubmed", "documents_write"],
	});
	assert.deepEqual(scopeToSend("all", chosen), { access: "all", tools: [] });
});

test("a limited key needs a group", () => {
	assert.equal(scopeIsComplete("read", new Set()), false);
	assert.equal(scopeIsComplete("read", new Set<KeyTool>(["documents_write"])), false);
	assert.equal(scopeIsComplete("all", new Set()), true);
});

test("a key is summarised in one line", () => {
	assert.equal(scopeSummary("all", []), "All access");
	assert.equal(scopeSummary("read", ["notes_search", "pubmed"]), "Read only: Notes search, PubMed");
});
