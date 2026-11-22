import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import * as DropdownMenuPrimitive from "@radix-ui/react-dropdown-menu";
import { NextIntlClientProvider } from "next-intl";
import { createElement, type ReactElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { groupMenuTools, type MenuToolEntry } from "@/features/composer-tools/tool-menu-groups";
import { ComposerToolsDrawerBody } from "@/features/composer-tools/ui/composer-tools-drawer";
import {
	ComposerToolsButton,
	ComposerToolsMenuItems,
} from "@/features/composer-tools/ui/composer-tools-menu";
import type { ComposerTools } from "@/features/composer-tools/use-composer-tools";

const messages = JSON.parse(readFileSync(join(process.cwd(), "messages", "en.json"), "utf8"));

function render(element: ReactElement): string {
	return renderToStaticMarkup(
		createElement(NextIntlClientProvider, {
			locale: "en",
			messages,
			timeZone: "UTC",
			// biome-ignore lint/correctness/noChildrenProp: the provider's props type requires children
			children: element,
		})
	);
}

const noop = () => undefined;
const entry = (name: string, group?: string, connector?: string): MenuToolEntry => ({
	name,
	description: name,
	enabled_by_default: true,
	...(group ? { group, connector } : {}),
});

// What GET /api/v1/agent/tools lists for an account with Exa connected, a
// deployment with the browser, and one MCP server.
const listed = [
	"search_knowledge_base",
	"add_sources",
	"exa_web_search",
	"pubmed_search",
	"arxiv_search",
	"preprint_search",
	"web_crawl",
	"browse_page",
	"update_memory",
	"draw_figure",
	"create_automation",
].map((name) => entry(name));
listed.push(entry("lookup_ticket", "Tickets", "mcp"));

function menuHtml(disabled: string[]): string {
	return render(
		createElement(
			DropdownMenuPrimitive.Root,
			{ open: true },
			createElement(
				DropdownMenuPrimitive.Content,
				null,
				createElement(ComposerToolsMenuItems, {
					menu: groupMenuTools(listed),
					disabled: new Set(disabled),
					onToggle: noop,
					onToggleGroup: noop,
					loading: false,
				})
			)
		)
	);
}

test("the pill shows its label on desktop and only an icon when compact", () => {
	const desktop = render(createElement(ComposerToolsButton, { compact: false }));
	assert.match(desktop, /aria-label="Choose the assistant&#x27;s tools"/);
	assert.match(desktop, />Tools</);
	const compact = render(createElement(ComposerToolsButton, { compact: true }));
	assert.doesNotMatch(compact, />Tools</);
	assert.match(compact, /aria-label="Choose the assistant&#x27;s tools"/);
});

test("every tool is a switch, grouped, and several can be off at once", () => {
	const html = menuHtml(["arxiv_search", "web_crawl"]);
	for (const heading of [
		"Your sources",
		"Web",
		"Research papers",
		"Assistant",
		"Your connections",
	]) {
		assert.match(html, new RegExp(`>${heading}<`), heading);
	}
	for (const name of [
		"Search PubMed",
		"Open pages in a browser",
		"Draw figure",
		"Create automation",
	]) {
		assert.match(html, new RegExp(`>${name}<`), name);
	}
	// One checkbox item per own tool; the two switched off say so.
	assert.equal(html.match(/role="menuitemcheckbox"/g)?.length, 11);
	assert.equal(html.match(/role="menuitemcheckbox"[^>]*aria-checked="false"/g)?.length, 2);
	// No "pick one for the next message" wording is left.
	assert.doesNotMatch(html, /next message/i);
});

test("a connection is one row with one switch", () => {
	const html = menuHtml([]);
	assert.match(html, />Tickets</);
	assert.match(html, /aria-label="Tickets"/);
});

test("the phone's drawer lists the same switches, grouped the same way", () => {
	const tools: ComposerTools = {
		menu: groupMenuTools(listed),
		disabled: new Set(["pubmed_search"]),
		toggle: noop,
		toggleGroup: noop,
		loading: false,
	};
	const html = render(
		createElement(ComposerToolsDrawerBody, { tools, openGroup: null, onOpenGroup: noop })
	);
	for (const heading of [
		"Your sources",
		"Web",
		"Research papers",
		"Assistant",
		"Your connections",
	]) {
		assert.match(html, new RegExp(`>${heading}<`), heading);
	}
	assert.equal(html.match(/role="switch"/g)?.length, 12);
	assert.match(
		html,
		/aria-label="Search PubMed"[^>]*aria-checked="false"|aria-checked="false"[^>]*aria-label="Search PubMed"/
	);
});
