import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { draftToRestore } from "@/features/composer-tools/failed-send-draft";

test("a failed send puts its text back in an empty composer", () => {
	assert.deepEqual(draftToRestore({ isEmpty: true }, { text: "summarise HFNC" }), {
		text: "summarise HFNC",
	});
});

test("text typed since the failure is never overwritten", () => {
	assert.deepEqual(draftToRestore({ isEmpty: false }, { text: "old" }), { text: null });
});

test("the engine hands the draft back on every send that never reached the server", () => {
	const engine = readFileSync(
		new URL("../../../lib/chat/stream-engine/engine.ts", import.meta.url),
		"utf8"
	);
	const start = engine.indexOf("export async function startNewChat");
	const end = engine.indexOf("export async function resumeChat");
	const body = engine.slice(start, end);
	// Thread creation and the pre-accept failure: the two ways a send can fail
	// before the server has the message.
	assert.equal((body.match(/restoreDraft\(\);/g) ?? []).length, 2);
	const thread = readFileSync(
		new URL("../../../components/assistant-ui/thread.tsx", import.meta.url),
		"utf8"
	);
	assert.ok(thread.includes("draftToRestore("));
});
