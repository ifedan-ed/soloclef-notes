import type { EmailImapAccount } from "../api/email-imap-api";
import type { JmapAccount } from "../api/jmap-mail-api";

/**
 * The two APIs a mailbox can live in (JMAP and IMAP, with Microsoft
 * mailboxes kept among the IMAP ones) shown as one list: the Mail connector
 * is one thing to the person, however each mailbox signs in.
 */
export type MailboxKind = "jmap" | "imap" | "microsoft";

export interface Mailbox {
	/** Unique across both lists (the two id spaces may meet). */
	key: string;
	kind: MailboxKind;
	/** The id its own API knows it by. */
	id: string;
	label: string;
	/** The sign-in name, almost always the address. */
	address: string;
	/** Where it lives, for the row's detail: a host, or host:port for IMAP. */
	server: string;
	needsReconnect: boolean;
	lastTestedAt: string | null;
	lastTestError: string | null;
	/** JMAP only: whether drafts can be sent from it. */
	canSend: boolean;
	createdAt: string | null;
}

/** An https origin's host, or the text as it is if it is not a URL. */
export function serverHost(serverUrl: string): string {
	try {
		return new URL(serverUrl).host;
	} catch {
		return serverUrl;
	}
}

/**
 * Both lists as one, oldest first (the order each API keeps), JMAP first so
 * the mailboxes that can draft lead. Pure, so the merge is tested alone.
 */
export function mergeMailboxes(jmap: JmapAccount[], imap: EmailImapAccount[]): Mailbox[] {
	const fromJmap = jmap.map(
		(account): Mailbox => ({
			key: `jmap:${account.id}`,
			kind: "jmap",
			id: account.id,
			label: account.label,
			address: account.username,
			server: serverHost(account.server_url),
			needsReconnect: account.needs_reconnect,
			lastTestedAt: account.last_tested_at,
			lastTestError: account.last_test_error,
			canSend: account.can_send,
			createdAt: account.created_at,
		})
	);
	const fromImap = imap.map(
		(account): Mailbox => ({
			key: `imap:${account.id}`,
			kind: account.auth === "microsoft" ? "microsoft" : "imap",
			id: account.id,
			label: account.label,
			address: account.username,
			server: account.auth === "microsoft" ? account.host : `${account.host}:${account.port}`,
			needsReconnect: account.needs_reconnect,
			lastTestedAt: account.last_tested_at,
			lastTestError: account.last_test_error,
			canSend: false,
			createdAt: account.created_at,
		})
	);
	return [...fromJmap, ...fromImap];
}

/** What a mailbox's status line says, before it is put in words. */
export type MailboxHealth =
	| { state: "reconnect" }
	| { state: "failed"; message: string; at: string | null }
	| { state: "working"; at: string }
	| { state: "untested" };

/**
 * A refused sign-in outranks everything (nothing reads the mailbox until it
 * is fixed); then the last test, failed or passed; then nothing known.
 */
export function mailboxHealth(mailbox: Mailbox): MailboxHealth {
	if (mailbox.needsReconnect) return { state: "reconnect" };
	if (mailbox.lastTestError) {
		return { state: "failed", message: mailbox.lastTestError, at: mailbox.lastTestedAt };
	}
	if (mailbox.lastTestedAt) return { state: "working", at: mailbox.lastTestedAt };
	return { state: "untested" };
}

/** How many mailboxes need the person: the Mail card says so first. */
export function needingAttention(mailboxes: Mailbox[]): number {
	return mailboxes.filter((mailbox) => {
		const health = mailboxHealth(mailbox).state;
		return health === "reconnect" || health === "failed";
	}).length;
}

/**
 * A typed server address as the https origin the API takes. Any address on
 * the server will do (its base address, its web mail, or its JMAP session
 * URL): the session is always found at /.well-known/jmap on that origin. A
 * bare host gets https:// (the only scheme allowed), which is filling in the
 * form's one possible answer, not guessing a server. Null for anything that
 * is not https with a dotted host.
 */
export function normalizedServerUrl(typed: string): string | null {
	const trimmed = typed.trim();
	if (!trimmed) return null;
	const withScheme = /^[a-z][a-z0-9+.-]*:\/\//i.test(trimmed) ? trimmed : `https://${trimmed}`;
	let parsed: URL;
	try {
		parsed = new URL(withScheme);
	} catch {
		return null;
	}
	if (parsed.protocol !== "https:" || parsed.username || parsed.password) return null;
	if (!parsed.hostname.includes(".")) return null;
	return parsed.origin;
}

/** Whether a mailbox matches the page's search: its name, address or server. */
export function mailboxMatches(mailbox: Mailbox, query: string): boolean {
	const needle = query.trim().toLowerCase();
	if (!needle) return true;
	return [mailbox.label, mailbox.address, mailbox.server, mailbox.kind].some((text) =>
		text.toLowerCase().includes(needle)
	);
}
