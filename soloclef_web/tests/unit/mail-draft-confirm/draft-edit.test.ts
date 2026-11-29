import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { NextIntlClientProvider } from "next-intl";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { type MailDraft, mailDraftSchema } from "@/features/mail-draft-confirm/api/mail-draft-api";
import { editRefusal } from "@/features/mail-draft-confirm/lib/edit-refusal";
import { fileKey, keptFiles } from "@/features/mail-draft-confirm/lib/kept-files";
import {
	formatRecipients,
	parseRecipients,
} from "@/features/mail-draft-confirm/lib/recipient-text";
import { DraftEditor } from "@/features/mail-draft-confirm/ui/draft-editor";
import { AppError, NotFoundError } from "@/lib/error";

// Run with: pnpm exec tsx --test tests/unit/mail-draft-confirm/draft-edit.test.ts

const file = (name: string) => ({
	name,
	type: "application/pdf",
	size: 2048,
	origin: `Document: ${name}`,
});

const draft: MailDraft = mailDraftSchema.parse({
	id: "0b6f9a1c-5d2e-4f3a-8b7c-1d2e3f4a5b6c",
	status: "pending",
	account: { id: "acct-1", label: "Home mail", username: "ada@example.org" },
	from: { name: "Ada Lovelace", email: "ada@example.org" },
	to: [
		{ name: "Lovelace, Byron", email: "byron@example.org" },
		{ name: "", email: "ben@example.org" },
	],
	cc: [],
	bcc: [{ name: "", email: "hidden@example.org" }],
	subject: "Invoice 42",
	body: "Hi Ben,\n<b>not bold</b>",
	attachments: [file("one.pdf"), file("two.pdf")],
	reply_to: null,
	outside_thread: [],
	created_at: "2026-11-12T10:00:00Z",
	expires_at: "2026-11-13T10:00:00Z",
	sent_at: null,
	failure: null,
	superseded_by: null,
	blocked: null,
	content_hash: "sha256:abc",
});

test("a recipient line reads back as the list it was written from", () => {
	const line = formatRecipients(draft.to);
	assert.equal(line, `"Lovelace, Byron" <byron@example.org>, ben@example.org`);
	assert.deepEqual(parseRecipients(line), draft.to);
	assert.deepEqual(parseRecipients(""), []);
	assert.deepEqual(parseRecipients(" , ;\n"), []);
});

test("a recipient line splits only between addresses", () => {
	assert.deepEqual(parseRecipients(`Ada <ada@example.org>; bo@example.org\ncy@example.org,`), [
		{ name: "Ada", email: "ada@example.org" },
		{ name: "", email: "bo@example.org" },
		{ name: "", email: "cy@example.org" },
	]);
	assert.deepEqual(parseRecipients(`"Say \\"hi\\", Al" <al@example.org>`), [
		{ name: 'Say "hi", Al', email: "al@example.org" },
	]);
	// Text that is not an address is passed on as written, for the server to
	// name in its refusal, never dropped.
	assert.deepEqual(parseRecipients("ben at example"), [{ name: "", email: "ben at example" }]);
	assert.equal(
		formatRecipients([{ name: 'A "B"', email: "a@example.org" }]),
		`"A \\"B\\"" <a@example.org>`
	);
});

test("removed files are held by what they are, not where they were", () => {
	const removed = new Set([fileKey(draft.attachments[0])]);
	assert.deepEqual(
		keptFiles(draft.attachments, removed).map(({ index }) => index),
		[1]
	);
	// The newer draft a refused save shows lost its first file elsewhere: the
	// person's removal of "two" still means "two", at its new position.
	const newer = [draft.attachments[1], file("three.pdf")];
	const kept = keptFiles(newer, new Set([fileKey(draft.attachments[1])]));
	assert.deepEqual(
		kept.map(({ index, file }) => [index, file.name]),
		[[1, "three.pdf"]]
	);
});

test("a refused edit keeps the person's text unless the draft can no longer be edited", () => {
	const coded = (status: number, code: string, message = "") =>
		new AppError(message, status, "", code);
	assert.deepEqual(
		editRefusal(coded(422, "draft_invalid", "The draft cannot be saved: it has no subject.")),
		{
			next: "stay",
			messageKey: "edit_invalid",
			detail: "The draft cannot be saved: it has no subject.",
		}
	);
	assert.deepEqual(editRefusal(coded(409, "draft_edit_conflict")), {
		next: "rebase",
		messageKey: "edit_conflict",
	});
	assert.equal(editRefusal(coded(410, "draft_replaced")).next, "close");
	assert.equal(editRefusal(coded(410, "draft_not_pending")).next, "close");
	assert.equal(editRefusal(new NotFoundError("gone", 404)).next, "close");
	assert.equal(editRefusal(new Error("offline")).next, "stay");
	assert.equal(editRefusal(coded(500, "")).next, "stay");
});

function rendered(element: ReturnType<typeof createElement>): string {
	const messages = JSON.parse(readFileSync(join(process.cwd(), "messages", "en.json"), "utf8"));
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

test("the editor opens on the draft's fields, with every file removable and no Send", () => {
	const html = rendered(
		createElement(DraftEditor, {
			draft,
			saving: false,
			onSave: async () => "saved" as const,
			onClose: () => {},
		})
	);
	assert.ok(
		html.includes(
			`&quot;Lovelace, Byron&quot; &lt;byron@example.org&gt;, ben@example.org</textarea>`
		)
	);
	assert.ok(html.includes(">hidden@example.org</textarea>"));
	assert.ok(html.includes("Ada Lovelace &lt;ada@example.org&gt;"));
	assert.ok(html.includes(">Invoice 42</textarea>"));
	// The body is text in a textarea, escaped, never markup.
	assert.ok(html.includes("&lt;b&gt;not bold&lt;/b&gt;"));
	assert.equal(html.match(/data-testid="mail-draft-edit-remove-file"/g)?.length, 2);
	assert.ok(html.includes('aria-label="Remove one.pdf"'));
	assert.ok(html.includes('data-testid="mail-draft-edit-save"'));
	assert.ok(!html.includes('data-testid="mail-draft-send"'));
});
