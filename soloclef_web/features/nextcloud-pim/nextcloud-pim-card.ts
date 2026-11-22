import { z } from "zod";

/**
 * The chat's Nextcloud contact, calendar and notes tools
 * (soloclef_assistant/nextcloudtools). The file tools are not here: they
 * have no card of their own.
 */
export const NEXTCLOUD_READ_TOOLS = [
	"search_nextcloud_contacts",
	"read_nextcloud_contact",
	"list_nextcloud_calendars",
	"list_nextcloud_events",
	"search_nextcloud_events",
	"read_nextcloud_event",
	"search_nextcloud_notes",
	"read_nextcloud_note",
] as const;

/** The tools that change something: each asks every time, on a card that shows the change. */
export const NEXTCLOUD_CHANGE_TOOLS = [
	"create_nextcloud_contact",
	"update_nextcloud_contact",
	"create_nextcloud_event",
	"update_nextcloud_event",
	"delete_nextcloud_event",
	"create_nextcloud_note",
	"update_nextcloud_note",
] as const;

export const NEXTCLOUD_PIM_TOOLS: readonly string[] = [
	...NEXTCLOUD_READ_TOOLS,
	...NEXTCLOUD_CHANGE_TOOLS,
];

const item = z.object({
	title: z.string(),
	start: z.string().optional(),
	end: z.string().optional(),
	all_day: z.boolean().optional(),
	/** The calendar, address book or category. */
	where: z.string().optional(),
});
export type NextcloudCardItem = z.infer<typeof item>;

/**
 * What the server's card allowlist lets through of a finished call
 * (nextcloudtools.Card): names and times only, never an address, a number or
 * a note's text, because a card is saved with the message and published with
 * a shared thread.
 */
const card = z.object({
	status: z.literal("completed"),
	kind: z.enum(["calendars", "events", "contacts", "notes", "event", "contact", "note", "change"]),
	items: z.array(item),
	more: z.boolean().optional(),
	change: z
		.object({
			done: z.enum(["created", "updated", "deleted"]),
			kind: z.enum(["event", "contact", "note"]),
			title: z.string(),
			link: z.string().optional(),
		})
		.optional(),
});
export type NextcloudCardData = z.infer<typeof card>;

/**
 * The card for a tool result, or null: a call running, waiting for approval,
 * failed, or a shape from another version. Null leaves the call in the
 * turn's trace like any other step.
 */
export function parseNextcloudCard(result: unknown): NextcloudCardData | null {
	const parsed = card.safeParse(result);
	if (!parsed.success) return null;
	if (parsed.data.kind === "change" && !parsed.data.change) return null;
	return parsed.data;
}

const NOUNS: Record<string, [string, string]> = {
	calendars: ["calendar", "calendars"],
	events: ["event", "events"],
	contacts: ["contact", "contacts"],
	notes: ["note", "notes"],
};

const DONE: Record<string, Record<string, string>> = {
	created: { event: "Added an event", contact: "Added a contact", note: "Wrote a note" },
	updated: { event: "Changed an event", contact: "Changed a contact", note: "Changed a note" },
	deleted: { event: "Deleted an event", contact: "Deleted a contact", note: "Deleted a note" },
};

/** The card's one line: "3 events", "No contacts", "Changed an event". */
export function nextcloudCardSummary(data: NextcloudCardData): string {
	if (data.kind === "change" && data.change) {
		return DONE[data.change.done]?.[data.change.kind] ?? "Changed";
	}
	if (data.kind === "event") return "Event";
	if (data.kind === "contact") return "Contact";
	if (data.kind === "note") return "Note";
	const [one, many] = NOUNS[data.kind] ?? ["item", "items"];
	const count = data.items.length;
	if (count === 0) return `No ${many}`;
	const number = data.more ? `More than ${count}` : String(count);
	return `${number} ${count === 1 && !data.more ? one : many}`;
}

/** An event's time on one line: "Tue 2027-01-12 10:00 – 10:30", "Mon 2027-01-11, all day". */
export function itemWhen(entry: NextcloudCardItem): string | null {
	if (!entry.start) return null;
	if (entry.all_day) {
		return entry.end && entry.end !== entry.start
			? `${entry.start} – ${entry.end}`
			: `${entry.start}, all day`;
	}
	if (!entry.end) return entry.start;
	// The same day is written once.
	const [startDay, startTime] = splitDay(entry.start);
	const [endDay, endTime] = splitDay(entry.end);
	if (startDay && startDay === endDay) return `${startDay} ${startTime} – ${endTime}`;
	return `${entry.start} – ${entry.end}`;
}

function splitDay(text: string): [string, string] {
	const at = text.lastIndexOf(" ");
	return at > 0 ? [text.slice(0, at), text.slice(at + 1)] : ["", text];
}

const fieldChange = z.object({
	field: z.string(),
	before: z.string().optional(),
	after: z.string().optional(),
	lines: z.array(z.object({ op: z.enum([" ", "-", "+", "…"]), text: z.string() })).optional(),
});
export type NextcloudFieldChange = z.infer<typeof fieldChange>;

/** What an approved call will do (nextcloudtools.Change), worked out from Nextcloud as it is now. */
export const changePreviewSchema = z.object({
	action: z.enum(["create", "update", "delete"]),
	kind: z.enum(["event", "contact", "note"]),
	title: z.string(),
	where: z.string().optional(),
	scope: z.enum(["occurrence", "series"]).optional(),
	occurrence: z.string().optional(),
	/** How the series repeats, in the server's words ("Every Friday"). */
	repeats: z.string().optional(),
	fields: z.array(fieldChange).nullable(),
	note: z.string().optional(),
});
export type ChangePreview = z.infer<typeof changePreviewSchema>;

/** The preview route's answer: the change, or why it cannot be made. */
export const previewAnswerSchema = z.object({
	preview: changePreviewSchema.optional(),
	refusal: z.string().optional(),
});
export type PreviewAnswer = z.infer<typeof previewAnswerSchema>;

/** The scope line of a change to a repeating event, or null. */
export function scopeText(preview: ChangePreview): string | null {
	if (preview.scope === "occurrence")
		return `This occurrence only: ${preview.occurrence ?? ""}`.trim();
	if (preview.scope === "series") return "Every occurrence";
	return null;
}
