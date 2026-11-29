import type { APIRequestContext, Page } from "@playwright/test";
import { BACKEND_URL } from "../helpers/api/auth";
import { expect, test, uniqueName } from "./fixtures";

/**
 * Editing a draft before sending it, on the Drafts waiting page (the chat
 * draws the same card): the edited recipients, subject and text are saved
 * and shown, the card's new confirmation is for the edited message, and an
 * edit of a draft that changed meanwhile in another tab is refused with the
 * person's text kept, never laid over the other change.
 *
 * The draft is seeded as the Drafts waiting spec seeds it. Nothing here
 * presses Send; that what is sent is the edited message is the guard's
 * test, against a real Postgres (soloclef_assistant/maildrafts).
 */

const SHOTS = process.env.E2E_SCREENSHOT_DIR;
const EMAIL = process.env.PLAYWRIGHT_TEST_EMAIL ?? "e2e-test@soloclef.net";
const SECRET = process.env.E2E_MINT_SECRET ?? "e2e-mint-secret-not-for-production";
const PAGE = "/dashboard/mail/drafts";

async function seedDraft(request: APIRequestContext, subject: string) {
	const draft = await request.post(`${BACKEND_URL}/__e2e__/seed/mail-draft`, {
		data: {
			email: EMAIL,
			subject,
			body: "Hello Ben,\n\nThe invoice is paid.\n\nAda",
			to: ["ben@example.test"],
			mailbox: "Work",
		},
		headers: {
			"X-E2E-Mint-Secret": SECRET,
			Origin: process.env.PLAYWRIGHT_BASE_URL ?? BACKEND_URL,
		},
	});
	expect(draft.status(), await draft.text()).toBe(201);
	return ((await draft.json()) as { draft_id: string }).draft_id;
}

/** Opens the page in the theme given, and the card of the draft with this id. */
async function openCard(page: Page, draftId: string, theme: "light" | "dark") {
	await page.addInitScript((value) => localStorage.setItem("soloclef-theme", value), theme);
	await page.goto(PAGE);
	// Found by id, not subject: an open editor holds the subject in a field.
	const item = page.locator(`[data-testid="drafts-waiting-item"][data-draft-id="${draftId}"]`);
	await expect(item).toBeVisible();
	const card = item.getByTestId("mail-draft-card");
	await expect(card.getByTestId("mail-draft-edit")).toBeEnabled();
	return { item, card };
}

async function shot(page: Page, name: string, project: string) {
	if (!SHOTS) return;
	await page.screenshot({ path: `${SHOTS}/${name}-${project}.png`, fullPage: true });
}

for (const theme of ["light", "dark"] as const) {
	test(`a draft is edited and the card shows what Send would send (${theme})`, async ({
		page,
		request,
	}, testInfo) => {
		const subject = uniqueName("Invoice paid");
		const draftId = await seedDraft(request, subject);
		const { item, card } = await openCard(page, draftId, theme);

		await card.getByTestId("mail-draft-edit").click();
		const editor = card.getByTestId("mail-draft-editor");
		await expect(editor.getByTestId("mail-draft-edit-to")).toHaveValue("ben@example.test");
		// Send is never offered while the editor is open.
		await expect(card.getByTestId("mail-draft-send")).toHaveCount(0);

		await editor
			.getByTestId("mail-draft-edit-to")
			.fill("Ben <ben@example.test>, cleo@example.test");
		await editor.getByTestId("mail-draft-edit-cc").fill("Dana Reyes <dana@example.test>");
		const edited = `${subject} (corrected: paid in full on 12 November, receipt follows)`;
		await editor.getByTestId("mail-draft-edit-subject").fill(edited);
		await editor
			.getByTestId("mail-draft-edit-body")
			.fill("Hello Ben and Cleo,\n\nThe invoice is paid; the receipt follows.\n\nAda");
		await item.scrollIntoViewIfNeeded();
		await shot(page, `draft-edit-editor-${theme}`, testInfo.project.name);

		await editor.getByTestId("mail-draft-edit-save").click();
		await expect(editor).toHaveCount(0);
		await expect(card.getByText(edited)).toBeVisible();
		await expect(card.getByText("cleo@example.test", { exact: true })).toBeVisible();
		await expect(card.getByText("Dana Reyes")).toBeVisible();
		await expect(card.getByText("the receipt follows.", { exact: false })).toBeVisible();
		// The new confirmation is for the edited message: its recipients are
		// the ones the unusual point lists, and Send waits for the tick.
		const send = card.getByTestId("mail-draft-send");
		await expect(send).toBeDisabled();
		await expect(
			card.getByText("cleo@example.test, dana@example.test", { exact: false })
		).toBeVisible();
		await shot(page, `draft-edit-saved-${theme}`, testInfo.project.name);

		// Read again from the server, the edit is what is stored.
		await page.reload();
		const again = page.locator(`[data-draft-id="${draftId}"]`);
		await expect(again.getByText("Dana Reyes")).toBeVisible();
	});
}

test("an edit refused for an address keeps the person's text and says why", async ({
	page,
	request,
}, testInfo) => {
	const subject = uniqueName("Lunch");
	const draftId = await seedDraft(request, subject);
	const { card } = await openCard(page, draftId, "light");
	await card.getByTestId("mail-draft-edit").click();
	const editor = card.getByTestId("mail-draft-editor");
	await editor.getByTestId("mail-draft-edit-to").fill("ben at example");
	await editor.getByTestId("mail-draft-edit-save").click();
	await expect(card.getByText("Your changes weren't saved.")).toBeVisible();
	await expect(card.getByText(/is not an email address/)).toBeVisible();
	await expect(editor.getByTestId("mail-draft-edit-to")).toHaveValue("ben at example");
	await shot(page, "draft-edit-invalid-light", testInfo.project.name);
});

test("an edit of a draft changed in another tab is not saved over it", async ({
	page,
	context,
	request,
}, testInfo) => {
	const subject = uniqueName("Agenda");
	const draftId = await seedDraft(request, subject);
	const first = await openCard(page, draftId, "dark");
	const other = await context.newPage();
	const second = await openCard(other, draftId, "dark");

	// Both tabs open the editor on the same draft; the other tab saves first.
	await first.card.getByTestId("mail-draft-edit").click();
	await second.card.getByTestId("mail-draft-edit").click();
	await second.card.getByTestId("mail-draft-edit-body").fill("Saved in the other tab.");
	await second.card.getByTestId("mail-draft-edit-save").click();
	await expect(second.card.getByText("Saved in the other tab.")).toBeVisible();
	await other.close();

	const editor = first.card.getByTestId("mail-draft-editor");
	await editor.getByTestId("mail-draft-edit-body").fill("Written in this tab.");
	await editor.getByTestId("mail-draft-edit-save").click();
	await expect(first.card.getByText(/changed while you were editing it/)).toBeVisible();
	// The person's text is kept; the other tab's is what is stored.
	await expect(editor.getByTestId("mail-draft-edit-body")).toHaveValue("Written in this tab.");
	await first.item.scrollIntoViewIfNeeded();
	await shot(page, "draft-edit-conflict-dark", testInfo.project.name);
	await editor.getByTestId("mail-draft-edit-cancel").click();
	await expect(first.card.getByText("Saved in the other tab.")).toBeVisible();

	// Saving again, knowing, replaces it.
	await first.card.getByTestId("mail-draft-edit").click();
	await editor.getByTestId("mail-draft-edit-body").fill("Written in this tab.");
	await editor.getByTestId("mail-draft-edit-save").click();
	await expect(first.card.getByText("Written in this tab.")).toBeVisible();
});
