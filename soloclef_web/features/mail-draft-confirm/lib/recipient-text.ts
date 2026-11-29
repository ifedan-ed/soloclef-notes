import type { DraftAddress } from "../api/mail-draft-api";

/**
 * A recipient field as the person edits it: one line of addresses separated
 * by commas, each `Name <address>` or a bare address, the form every mail
 * program uses. The server checks each address again (maildrafts.Edit); this
 * only turns the line into the list it takes and back.
 */

/** A name with a comma, a quote or angle brackets is quoted, so it reads back as one name. */
function quotedName(name: string): string {
	return /[",;<>()\\]/.test(name) ? `"${name.replace(/["\\]/g, "\\$&")}"` : name;
}

export function formatRecipients(addresses: DraftAddress[]): string {
	return addresses
		.map(({ name, email }) => (name ? `${quotedName(name)} <${email}>` : email))
		.join(", ");
}

/**
 * Splits the line at commas, semicolons and line breaks that are outside a
 * quoted name and outside angle brackets, so `"Lovelace, Ada" <ada@x>` stays
 * one recipient.
 */
function splitRecipients(text: string): string[] {
	const parts: string[] = [];
	let current = "";
	let quoted = false;
	let bracketed = false;
	for (let index = 0; index < text.length; index++) {
		const char = text[index];
		if (quoted && char === "\\" && index + 1 < text.length) {
			current += char + text[++index];
			continue;
		}
		if (char === '"' && !bracketed) quoted = !quoted;
		else if (char === "<" && !quoted) bracketed = true;
		else if (char === ">" && !quoted) bracketed = false;
		else if (!quoted && !bracketed && (char === "," || char === ";" || char === "\n")) {
			parts.push(current);
			current = "";
			continue;
		}
		current += char;
	}
	parts.push(current);
	return parts.map((part) => part.trim()).filter((part) => part !== "");
}

function unquoted(name: string): string {
	const trimmed = name.trim();
	if (trimmed.length >= 2 && trimmed.startsWith('"') && trimmed.endsWith('"')) {
		return trimmed.slice(1, -1).replace(/\\(.)/g, "$1");
	}
	return trimmed;
}

/**
 * The line as a list of addresses. Text that is not an address is passed
 * on as written (as the address), so the server names it in its refusal
 * instead of the card dropping it without a word.
 */
export function parseRecipients(text: string): DraftAddress[] {
	return splitRecipients(text).map((part) => {
		const named = /^(.*)<([^<>]*)>$/.exec(part);
		if (named) return { name: unquoted(named[1]), email: named[2].trim() };
		return { name: "", email: part };
	});
}
