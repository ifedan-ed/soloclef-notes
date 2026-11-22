import assert from "node:assert/strict";
import test from "node:test";
import {
	connectorDisplayName,
	matchesQuery,
} from "@/components/assistant-ui/connector-popup/utils/connector-search";

test("a card is found by its name or its words; an empty search finds all", () => {
	assert.equal(matchesQuery("", ["Nextcloud"]), true);
	assert.equal(matchesQuery("  drive ", ["Google Drive", "files"]), true);
	assert.equal(matchesQuery("FILES", ["Nextcloud", "files"]), true);
	assert.equal(matchesQuery("mail", ["Nextcloud", "files"]), false);
});

test("a connection's card name is its identifier", () => {
	assert.equal(connectorDisplayName("Google Drive - ada@example.org"), "ada@example.org");
	assert.equal(connectorDisplayName("My tools"), "My tools");
});
