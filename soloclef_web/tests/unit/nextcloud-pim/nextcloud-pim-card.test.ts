import assert from "node:assert/strict";
import test from "node:test";
import {
	changePreviewSchema,
	itemWhen,
	nextcloudCardSummary,
	parseNextcloudCard,
	previewAnswerSchema,
	scopeText,
} from "../../../features/nextcloud-pim/nextcloud-pim-card";

// Payloads as the server's allowlist sends them (soloclef_assistant/nextcloudtools, Card).
const events = {
	status: "completed",
	kind: "events",
	items: [
		{
			title: "Standup",
			start: "Tue 2027-01-12 10:00",
			end: "Tue 2027-01-12 10:30",
			where: "Personal",
		},
		{
			title: "Trip",
			start: "Mon 2027-01-11",
			end: "Tue 2027-01-12",
			all_day: true,
			where: "Personal",
		},
	],
	more: true,
};

test("a read's card is counted, and an event's time is written once per day", () => {
	const card = parseNextcloudCard(events);
	assert.ok(card);
	assert.equal(nextcloudCardSummary(card), "More than 2 events");
	assert.equal(nextcloudCardSummary({ ...card, more: false, items: [card.items[0]] }), "1 event");
	assert.equal(nextcloudCardSummary({ ...card, items: [], more: false }), "No events");
	assert.equal(itemWhen(card.items[0]), "Tue 2027-01-12 10:00 – 10:30");
	assert.equal(itemWhen(card.items[1]), "Mon 2027-01-11 – Tue 2027-01-12");
	assert.equal(
		itemWhen({ title: "x", start: "Mon 2027-01-11", end: "Mon 2027-01-11", all_day: true }),
		"Mon 2027-01-11, all day"
	);
	assert.equal(itemWhen({ title: "Ada" }), null);
});

test("a change's card names what was done", () => {
	const card = parseNextcloudCard({
		status: "completed",
		kind: "change",
		items: [],
		change: {
			done: "updated",
			kind: "contact",
			title: "Ada",
			link: "https://cloud.example/index.php/apps/contacts",
		},
	});
	assert.ok(card);
	assert.equal(nextcloudCardSummary(card), "Changed a contact");
	// A change card without its change, a running call, or another tool's shape: no card.
	assert.equal(parseNextcloudCard({ status: "completed", kind: "change", items: [] }), null);
	assert.equal(parseNextcloudCard({ status: "completed", result_length: 120 }), null);
	assert.equal(parseNextcloudCard(undefined), null);
});

test("a preview is read as the server sends it, with its scope said plainly", () => {
	const answer = previewAnswerSchema.parse({
		preview: {
			action: "update",
			kind: "event",
			title: "Standup",
			where: "Personal",
			scope: "occurrence",
			occurrence: "Tue 2027-01-12 10:00",
			repeats: "Every Tuesday",
			fields: [
				{
					field: "When",
					before: "Tue 2027-01-12 10:00–10:30 (Africa/Lagos)",
					after: "Tue 2027-01-12 11:00–11:30 (Africa/Lagos)",
				},
				{
					field: "Description",
					lines: [
						{ op: "…", text: "3 lines unchanged" },
						{ op: "-", text: "a" },
						{ op: "+", text: "b" },
					],
				},
			],
		},
	});
	assert.ok(answer.preview);
	assert.equal(answer.preview.repeats, "Every Tuesday");
	assert.equal(scopeText(answer.preview), "This occurrence only: Tue 2027-01-12 10:00");
	assert.equal(scopeText({ ...answer.preview, scope: "series" }), "Every occurrence");
	assert.equal(scopeText({ ...answer.preview, scope: undefined }), null);
	// A change with no fields (Go's nil list) is still a preview.
	assert.ok(
		changePreviewSchema.safeParse({ action: "delete", kind: "note", title: "x", fields: null })
			.success
	);
	assert.equal(
		previewAnswerSchema.parse({ refusal: "That calendar is read-only." }).refusal,
		"That calendar is read-only."
	);
});
