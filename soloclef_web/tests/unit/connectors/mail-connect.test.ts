import assert from "node:assert/strict";
import test from "node:test";
import { emailImapAccountSchema } from "@/features/mail-connect/api/email-imap-api";
import { jmapAccountSchema } from "@/features/mail-connect/api/jmap-mail-api";
import {
	mailboxHealth,
	mailboxMatches,
	mergeMailboxes,
	needingAttention,
	normalizedServerUrl,
} from "@/features/mail-connect/lib/mailboxes";

// Run with: pnpm exec tsx --test tests/unit/connectors/mail-connect.test.ts

const jmap = jmapAccountSchema.parse({
	id: "j1",
	label: "Work",
	server_url: "https://mail.example.org",
	username: "ada@example.org",
	can_send: true,
	needs_reconnect: false,
	last_tested_at: "2026-11-20T08:30:00Z",
	last_test_error: null,
	created_at: null,
	// A field the API never sends must not reach page state.
	app_password: "leaked",
});
const imap = emailImapAccountSchema.parse({
	id: "i1",
	label: "Home",
	host: "imap.example.net",
	port: 993,
	use_tls: true,
	username: "ada@example.net",
	created_at: null,
	last_test_error: "The mail server refused the sign-in",
	last_tested_at: "2026-11-21T08:30:00Z",
});
// An older server sends neither last-test field; the row still parses.
const microsoft = emailImapAccountSchema.parse({
	id: "m1",
	label: "Outlook",
	host: "outlook.office365.com",
	port: 993,
	use_tls: true,
	username: "ada@outlook.example",
	created_at: null,
	auth: "microsoft",
	needs_reconnect: true,
});

test("both lists become one, JMAP first, keyed apart, with no secret", () => {
	const merged = mergeMailboxes([jmap], [imap, microsoft]);
	assert.deepEqual(
		merged.map((m) => [m.key, m.kind, m.server]),
		[
			["jmap:j1", "jmap", "mail.example.org"],
			["imap:i1", "imap", "imap.example.net:993"],
			["imap:m1", "microsoft", "outlook.office365.com"],
		]
	);
	assert.equal(JSON.stringify(merged).includes("leaked"), false);
	assert.equal(merged[0].canSend, true);
	assert.equal(merged[1].canSend, false);
});

test("a mailbox's health: a refusal first, then the last test, then nothing", () => {
	const [first, second, third] = mergeMailboxes([jmap], [imap, microsoft]);
	assert.deepEqual(mailboxHealth(first), { state: "working", at: "2026-11-20T08:30:00Z" });
	assert.equal(mailboxHealth(second).state, "failed");
	assert.deepEqual(mailboxHealth(third), { state: "reconnect" });
	assert.equal(needingAttention([first, second, third]), 2);
	assert.equal(mailboxHealth({ ...first, lastTestedAt: null }).state, "untested");
});

test("any https address on the server is taken, as its origin", () => {
	assert.equal(normalizedServerUrl("mail.example.org"), "https://mail.example.org");
	assert.equal(normalizedServerUrl(" https://Mail.Example.org/ "), "https://mail.example.org");
	// The JMAP session URL itself: the session is found from its origin.
	assert.equal(
		normalizedServerUrl("https://mail.example.org/jmap/session"),
		"https://mail.example.org"
	);
	assert.equal(normalizedServerUrl("http://mail.example.org"), null);
	assert.equal(normalizedServerUrl("https://user:pw@mail.example.org"), null);
	assert.equal(normalizedServerUrl("localhost"), null);
	assert.equal(normalizedServerUrl(""), null);
});

test("search finds a mailbox by name, address, server or kind", () => {
	const [first] = mergeMailboxes([jmap], []);
	for (const query of ["work", "ADA@", "mail.example", "jmap", ""]) {
		assert.equal(mailboxMatches(first, query), true, query);
	}
	assert.equal(mailboxMatches(first, "imap"), false);
});
