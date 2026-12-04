import fs from "node:fs";
import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { STEP_ANNOUNCE_SETTLE_MS } from "../../features/chat-messages/timeline/settled-announcement";
import { addNoteSource } from "../helpers/api/notebooks";
import { assistantMessages, send } from "../helpers/ui/chat";
import { stubChatStream } from "../helpers/ui/chat-stream-stub";
import {
	ACCOUNTS,
	ANSWER,
	HEAD,
	QUESTION,
	SEARCHES,
	savedRows,
	search,
	stepEnds,
	stepStarts,
	TAIL,
	TASK,
} from "../helpers/ui/email-search-turn";
import { expect, openNotebook, test } from "./fixtures";

/**
 * While an answer works, its steps are one line that changes as it works (the
 * step it is on, with its icon, next to the clock), not a list that grows a
 * row per step. The steps are listed only in Summary: a dialog on a computer,
 * a drawer on a phone, opened from that line while it works, or from Summary
 * in the finished answer's action row. A finished answer has no step line
 * (2026-12-02: "just showing progress is enough"), live or reloaded.
 *
 * The turn is the one the owner asked about (tests/helpers/ui/email-search-turn.ts),
 * streamed through the browser-side stub (tests/helpers/ui/chat-stream-stub.ts),
 * so the page can be looked at mid-answer.
 * SHOTS_DIR=<dir> also saves a screenshot at each stage.
 */

async function shot(page: Page, name: string, project: string) {
	const dir = process.env.SHOTS_DIR;
	if (!dir) return;
	fs.mkdirSync(dir, { recursive: true });
	await page.screenshot({ path: path.join(dir, `${project}-${name}.png`) });
}

/**
 * The answer's one line: the header's button (by tag: an open Summary hides
 * the page behind it from the accessibility tree).
 */
const lineOf = (answer: Locator) =>
	answer.getByTestId("assistant-turn-header").locator("button").first();

/** Summary, the dialog (computer) or drawer (phone) that lists the steps. */
const summaryOf = (page: Page) => page.getByTestId("turn-summary");

/**
 * The line is out of a screen reader's reach of the steps: the header reads as
 * its line (and, while the answer works, the step said), nothing of the list.
 */
async function expectListOutOfReach(answer: Locator) {
	const tree = await answer.getByTestId("assistant-turn-header").ariaSnapshot();
	expect(tree).not.toContain("Provider reasoning");
	expect(tree).not.toContain("Listed email accounts");
	const roles = tree
		.split("\n")
		.filter((line) => line.startsWith("- "))
		.map((line) => line.slice(2).split(/[\s:]/)[0]);
	expect(roles.length).toBeGreaterThan(0);
	for (const role of roles) expect(["button", "status"]).toContain(role);
}

async function expectOneLine(page: Page, answer: Locator, title: string) {
	await expect(answer.getByTestId("assistant-turn-header")).toHaveCount(1);
	await expect(lineOf(answer)).toContainText(title);
	await expect(lineOf(answer).getByTestId("assistant-turn-step-icon")).toBeVisible();
	await expect(lineOf(answer)).toHaveAttribute("aria-expanded", "false");
	await expect(summaryOf(page)).toHaveCount(0);
	await expectListOutOfReach(answer);
}

/** A finished answer: no step line, Summary in its action row. */
async function expectFinished(answer: Locator) {
	await expect(answer.getByTestId("assistant-turn-header")).toHaveCount(0);
	await expect(answer.getByTestId("turn-summary-button")).toBeVisible();
}

async function closeSummary(page: Page) {
	await page.keyboard.press("Escape");
	await expect(summaryOf(page)).toHaveCount(0);
}

test("an answer's steps are one line while it works; Summary lists them, live and after", async ({
	page,
	request,
	token,
	notebook,
}, testInfo) => {
	const project = testInfo.project.name;
	await addNoteSource(request, token, notebook.id, "Inbox notes", "Mail notes.");
	const stream = await stubChatStream(page);
	await openNotebook(page, notebook.id, "Chat");
	await send(page, QUESTION);
	await stream.whenConnected();
	const answer = assistantMessages(page).last();

	// Thinking: the line is the reasoning step.
	await stream.push(HEAD);
	await expect(lineOf(answer)).toContainText("Reasoning");
	await shot(page, "01-thinking", project);
	await expectOneLine(page, answer, "Reasoning");

	// Tool steps: each one replaces the last on the same line.
	await stream.push([...TASK, ...stepStarts(ACCOUNTS, 1)]);
	await expectOneLine(page, answer, "Listing email accounts");
	await stream.push(stepEnds(ACCOUNTS, 1));
	for (let n = 0; n < 3; n += 1) {
		await stream.push([...stepStarts(search(n), n + 2), ...stepEnds(search(n), n + 2)]);
	}
	await stream.push(stepStarts(search(3), 5));
	await expect(lineOf(answer)).toContainText("Searching email");
	await shot(page, "02-working", project);
	await expectOneLine(page, answer, "Searching email");

	// Summary, from the line, mid-answer.
	await lineOf(answer).click();
	await expect(lineOf(answer)).toHaveAttribute("aria-expanded", "true");
	const live = summaryOf(page);
	await expect(live.getByText("Listed email accounts", { exact: true })).toBeVisible();
	await expect(live.getByText("Searched email", { exact: true })).toHaveCount(3);
	await shot(page, "03-summary-while-working", project);
	await closeSummary(page);

	// Finished: no line; Summary in the action row lists every step.
	await stream.push(stepEnds(search(3), 5));
	for (let n = 4; n < SEARCHES; n += 1) {
		await stream.push([...stepStarts(search(n), n + 2), ...stepEnds(search(n), n + 2)]);
	}
	await stream.push(TAIL);
	await stream.close();
	await expect(answer).toContainText(ANSWER);
	await expect(page.getByRole("button", { name: "Send message" })).toBeVisible();
	await shot(page, "04-finished", project);
	await expectFinished(answer);
	await answer.getByTestId("turn-summary-button").click();
	await expect(summaryOf(page).getByText("Searched email", { exact: true })).toHaveCount(SEARCHES);
	await shot(page, "05-summary-finished", project);
	await closeSummary(page);

	// Reloaded from history: the same.
	const threadId = Number((await stream.requestBody()).chat_id);
	expect(threadId).toBeGreaterThan(0);
	await page.route(new RegExp(`/api/v1/threads/${threadId}(\\?.*)?$`), async (route) => {
		if (route.request().method() !== "GET") return route.continue();
		const real = await route.fetch();
		const body = (await real.json()) as { messages: unknown[] };
		await route.fulfill({ response: real, json: { ...body, messages: savedRows(threadId) } });
	});
	await openNotebook(page, notebook.id, "Chat");
	const reloaded = assistantMessages(page).last();
	await expect(reloaded).toContainText(ANSWER);
	await shot(page, "06-reloaded", project);
	await expectFinished(reloaded);
	await reloaded.getByTestId("turn-summary-button").click();
	const history = summaryOf(page);
	await expect(history.getByText("Listed email accounts", { exact: true })).toBeVisible();
	await expect(history.getByText("Searched email", { exact: true })).toHaveCount(SEARCHES);
	await expect(history.getByText("Reasoning", { exact: true })).toBeVisible();
	await shot(page, "07-reloaded-summary", project);
});

test("a screen reader hears the step the line settles on, once, and never the clock", async ({
	page,
	request,
	token,
	notebook,
}) => {
	await addNoteSource(request, token, notebook.id, "Inbox notes", "Mail notes.");
	const stream = await stubChatStream(page);
	await openNotebook(page, notebook.id, "Chat");
	await send(page, QUESTION);
	await stream.whenConnected();
	const answer = assistantMessages(page).last();

	// Every text the line's polite status region takes, in order.
	await page.evaluate(() => {
		const said: string[] = [];
		(window as unknown as { __said: string[] }).__said = said;
		let last = "";
		const read = () => {
			const text = [...document.querySelectorAll('[data-testid="assistant-turn-step-status"]')]
				.map((el) => el.textContent ?? "")
				.join("|");
			if (text === last) return;
			last = text;
			if (text) said.push(text);
		};
		new MutationObserver(read).observe(document.body, {
			subtree: true,
			childList: true,
			characterData: true,
		});
		read();
	});
	// The wait before the first step may be said or not ("Spellweaving"), as fast as the stub is.
	const heard = () =>
		page.evaluate(() =>
			(window as unknown as { __said: string[] }).__said.filter((text) => text !== "Spellweaving")
		);
	const settle = () => page.waitForTimeout(STEP_ANNOUNCE_SETTLE_MS + 700);

	await stream.push(HEAD);
	await expect.poll(heard).toEqual(["Reasoning"]);

	// A burst of steps at once: only the step the line stays on is said, without the clock.
	await stream.push([
		...TASK,
		...stepStarts(ACCOUNTS, 1),
		...stepEnds(ACCOUNTS, 1),
		...[0, 1, 2].flatMap((n) => [...stepStarts(search(n), n + 2), ...stepEnds(search(n), n + 2)]),
		...stepStarts(search(3), 5),
	]);
	await expect(lineOf(answer)).toContainText("Searching email");
	const status = answer.getByTestId("assistant-turn-step-status");
	await expect(status).toHaveText("Searching email");
	await expect(lineOf(answer)).toContainText(/\d(\.\d)?s/);
	await settle();
	expect(await heard()).toEqual(["Reasoning", "Searching email"]);

	// Flipping to "Searched email" and back to the step already said says nothing new.
	await stream.push([
		...stepEnds(search(3), 5),
		...stepStarts(search(4), 6),
		...stepEnds(search(4), 6),
		...stepStarts(search(5), 7),
	]);
	await settle();
	expect(await heard()).toEqual(["Reasoning", "Searching email"]);

	// Done: the region goes with the work.
	await stream.push([...stepEnds(search(5), 7), ...TAIL]);
	await stream.close();
	await expect(answer).toContainText(ANSWER);
	await expect(status).toHaveCount(0);
	expect(await heard()).toEqual(["Reasoning", "Searching email"]);
});
