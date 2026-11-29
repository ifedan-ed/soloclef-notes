import assert from "node:assert/strict";
import { mock, test } from "node:test";
import { connectableSource, connectLinkFor } from "@/features/notebooks/lib/research-connect-link";
import {
	connectionOf,
	keyChoiceOf,
	keyStatusOf,
	type WebSearchConnection,
	webSearchConnectApi,
	webSearchConnection,
} from "@/features/web-search-connect/api/web-search-connect-api";
import {
	isResearchSourcesKey,
	providerToConnect,
	webSearchConnectPath,
} from "@/features/web-search-connect/model/web-search-providers";
import { baseApiService } from "@/lib/apis/base-api.service";

const ownKey = { key_mask: "••••abcd", project_id: null, added_at: "2026-11-12T10:00:00Z" };

function row(over: Partial<WebSearchConnection>): WebSearchConnection {
	return { provider: "exa", server_key: false, own_key: null, uses: null, ...over };
}

test("the key is sent once, to its provider's route; removed by DELETE; chosen by PUT …/uses", async (t) => {
	const saved = row({ own_key: ownKey, uses: "own" });
	const put = mock.method(baseApiService, "put", async () => saved);
	const del = mock.method(baseApiService, "delete", async () => null);
	const get = mock.method(baseApiService, "get", async () => ({ providers: [saved] }));
	t.after(() => mock.restoreAll());

	assert.deepEqual(await webSearchConnectApi.connect("exa", "exa-key"), saved);
	assert.equal(put.mock.calls[0].arguments[0], "/api/v1/connectors/web-search/exa");
	assert.deepEqual(put.mock.calls[0].arguments[2], { body: { api_key: "exa-key" } });

	// Browserbase sends its project with the key.
	await webSearchConnectApi.connect("browserbase", "bb-key", "proj-1");
	assert.equal(put.mock.calls[1].arguments[0], "/api/v1/connectors/web-search/browserbase");
	assert.deepEqual(put.mock.calls[1].arguments[2], {
		body: { api_key: "bb-key", project_id: "proj-1" },
	});

	await webSearchConnectApi.choose("tavily", "server");
	assert.equal(put.mock.calls[2].arguments[0], "/api/v1/connectors/web-search/tavily/uses");
	assert.deepEqual(put.mock.calls[2].arguments[2], { body: { uses: "server" } });

	await webSearchConnectApi.disconnect("tavily");
	assert.equal(del.mock.calls[0].arguments[0], "/api/v1/connectors/web-search/tavily");

	assert.deepEqual(await webSearchConnectApi.list(), [saved]);
	assert.equal(get.mock.calls[0].arguments[0], "/api/v1/connectors/web-search");
});

test("the answer's shape is read exactly: a choice is server, own or none", () => {
	assert.equal(
		webSearchConnection.safeParse(row({ server_key: true, uses: "server" })).success,
		true
	);
	assert.equal(webSearchConnection.safeParse({ ...row({}), uses: "user" }).success, false);
	assert.equal(connectionOf(undefined, "tavily"), undefined);
	assert.equal(connectionOf([row({})], "browserbase"), null);
});

test("the card says whose key is used, and the dialog opens on it", () => {
	// No key anywhere.
	assert.deepEqual(keyStatusOf(row({})), { kind: "none" });
	assert.equal(keyChoiceOf(row({})), "own");
	// Only the server's.
	assert.deepEqual(keyStatusOf(row({ server_key: true, uses: "server" })), { kind: "server" });
	assert.equal(keyChoiceOf(row({ server_key: true, uses: "server" })), "server");
	// Their own, chosen.
	const mine = row({ server_key: true, own_key: ownKey, uses: "own" });
	assert.deepEqual(keyStatusOf(mine), { kind: "own", mask: "••••abcd" });
	assert.equal(keyChoiceOf(mine), "own");
	// Their own kept, the server's chosen.
	assert.deepEqual(keyStatusOf(row({ server_key: true, own_key: ownKey, uses: "server" })), {
		kind: "server",
	});
	// The server's chosen and gone: not set up, and the dialog shows their key.
	const stale = row({ own_key: ownKey, uses: null });
	assert.deepEqual(keyStatusOf(stale), { kind: "none" });
	assert.equal(keyChoiceOf(stale), "own");
});

test("the research box's link leads to that provider's dialog, and only for a missing key", () => {
	assert.equal(connectableSource("exa", "not_connected"), "exa");
	assert.equal(connectableSource("tavily", "not_connected"), "tavily");
	// Nothing to set up: a source this server does not search, or a scholarly one.
	assert.equal(connectableSource("exa", "not_available"), null);
	assert.equal(connectableSource("pubmed", "not_connected"), null);
	assert.equal(connectableSource("exa", undefined), null);
	assert.equal(connectLinkFor("exa"), "/dashboard/settings/connectors?connect=exa");
	assert.equal(
		providerToConnect(new URLSearchParams(webSearchConnectPath("tavily").split("?")[1])),
		"tavily"
	);
	assert.equal(providerToConnect(new URLSearchParams("connect=bing")), null);
});

test("a key change refreshes every notebook's research status and nothing else", () => {
	assert.equal(isResearchSourcesKey(["notebooks", 3, "research-sources"]), true);
	assert.equal(isResearchSourcesKey(["notebooks", 3, "sources"]), false);
	assert.equal(isResearchSourcesKey(["notebooks"]), false);
});
