import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");

test("a send carries no per-message tool pick: the tools are chosen once, in the menu", () => {
	const composer = read("../../../components/assistant-ui/thread.tsx");
	const engine = read("../../../lib/chat/stream-engine/engine.ts");
	const bodies = read("../../../lib/chat/stream-engine/turn-request-bodies.ts");
	for (const source of [composer, engine, bodies]) {
		assert.doesNotMatch(source, /preferredTool|preferred_tool|PreferredTool/);
	}
	// The one control, in the composer's row.
	assert.ok(composer.includes("<ComposerToolsMenu compact={!isDesktop} />"));
});

test("the + menu has no tools list of its own", () => {
	const composer = read("../../../components/assistant-ui/thread.tsx");
	const drawer = read("../../../components/assistant-ui/composer-add-menu-drawer.tsx");
	for (const source of [composer, drawer]) {
		assert.doesNotMatch(source, /Manage tools/);
	}
});
