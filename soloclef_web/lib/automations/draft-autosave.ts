/**
 * When an automation draft's card keeps the person's edits on the draft
 * (components/tool-ui/automation/use-automation-draft.ts, save): a moment
 * after they stop changing fields, and only when what they changed differs
 * from what the draft holds.
 */

import type { AutomationCreateRequest } from "@/contracts/types/automation.types";

/**
 * How long after the last change the card saves: long enough that typing a
 * name is one save, not one per letter; short enough that a change is kept
 * before the person turns to the chat to ask for another.
 */
export const AUTOSAVE_DELAY_MS = 800;

/** JSON with every object's keys sorted, so two requests compare by content, not key order. */
export function stableJson(value: unknown): string {
	if (Array.isArray(value)) return `[${value.map(stableJson).join(",")}]`;
	if (value !== null && typeof value === "object") {
		const entries = Object.entries(value as Record<string, unknown>)
			.filter(([, inner]) => inner !== undefined)
			.sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
		return `{${entries.map(([key, inner]) => `${JSON.stringify(key)}:${stableJson(inner)}`).join(",")}}`;
	}
	return JSON.stringify(value);
}

/**
 * The edited request to keep, or null when there is nothing to keep: the
 * person has not changed a field (opening a card must not rewrite the
 * draft, which would put the chat's version of it out of date for nothing),
 * the card cannot send it as it is, or it is what the draft already holds.
 */
export function requestToKeep(
	stored: AutomationCreateRequest,
	edited: AutomationCreateRequest | null,
	touched: boolean,
	problems: string[]
): AutomationCreateRequest | null {
	if (!touched || edited === null || problems.length > 0) return null;
	return stableJson(edited) === stableJson(stored) ? null : edited;
}
