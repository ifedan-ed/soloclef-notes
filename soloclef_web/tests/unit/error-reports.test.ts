import assert from "node:assert/strict";
import test from "node:test";

import { envelopeOf, errorEvent, errorTitle } from "@/lib/error-reports/envelope";
import { resetErrorReports, sendErrorReport } from "@/lib/error-reports/send";
import { stackFrames } from "@/lib/error-reports/stack-frames";

// Run with: pnpm exec tsx --test tests/unit/error-reports.test.ts

const V8_STACK = `TypeError: Cannot read properties of undefined (reading 'title')
    at NoteCard (https://notes.example.test/_next/static/chunks/app/page-3f2a9b1c.js:1:2345)
    at async loadNotes (https://notes.example.test/_next/static/chunks/main.js:2:10)
    at https://notes.example.test/_next/static/chunks/main.js:3:7
    at chrome-extension://abcdef/content.js:9:9`;

const GECKO_STACK = `NoteCard@https://notes.example.test/_next/static/chunks/app/page-3f2a9b1c.js:1:2345
loadNotes@https://notes.example.test/_next/static/chunks/main.js:2:10
@https://notes.example.test/_next/static/chunks/main.js:3:7`;

test("a V8 stack becomes frames, oldest first", () => {
	const frames = stackFrames(V8_STACK);
	assert.equal(frames.length, 4);
	assert.deepEqual(frames[3], {
		function: "NoteCard",
		filename: "https://notes.example.test/_next/static/chunks/app/page-3f2a9b1c.js",
		lineno: 1,
		colno: 2345,
		in_app: true,
	});
	assert.equal(frames[2].function, "async loadNotes");
	assert.equal(frames[1].function, undefined);
	assert.equal(frames[1].lineno, 3);
	assert.equal(frames[0].in_app, false, "an extension's frame is not the site's");
});

test("a Gecko or JavaScriptCore stack becomes the same frames", () => {
	const frames = stackFrames(GECKO_STACK);
	assert.equal(frames.length, 3);
	assert.equal(frames[2].function, "NoteCard");
	assert.equal(frames[2].colno, 2345);
	assert.equal(frames[0].function, undefined);
});

test("a message with an @ in it is not a frame", () => {
	assert.deepEqual(stackFrames("Error: no account for ann@example.test"), []);
	assert.deepEqual(stackFrames(undefined), []);
});

test("only an engine error keeps its message", () => {
	assert.deepEqual(errorTitle(new TypeError("x is undefined")), {
		type: "TypeError",
		value: "x is undefined",
	});
	assert.deepEqual(errorTitle(new Error("Notebook 'My diary' not found")), {
		type: "Error",
		value: "",
	});
	class ApiError extends Error {
		name = "ApiError";
	}
	assert.deepEqual(errorTitle(new ApiError("what she typed")), { type: "ApiError", value: "" });
	assert.deepEqual(errorTitle("a thrown string"), { type: "Error", value: "" });
	assert.deepEqual(errorTitle(undefined), { type: "Thrown value", value: "" });
});

test("the event carries the path, the browser and the build, nothing else", () => {
	const error = new TypeError("x is undefined");
	error.stack = V8_STACK;
	const event = errorEvent(error, {
		kind: "window-error",
		url: "https://notes.example.test/dashboard/3?q=private#top",
		userAgent: "Mozilla/5.0",
		release: "soloclef-web@abc123",
	});
	assert.match(event.event_id, /^[0-9a-f]{32}$/);
	assert.equal(event.request.url, "https://notes.example.test/dashboard/3");
	assert.deepEqual(event.request.headers, { "User-Agent": "Mozilla/5.0" });
	assert.equal(event.release, "soloclef-web@abc123");
	assert.equal(event.exception.values[0].stacktrace?.frames.length, 4);
	assert.ok(!("user" in event));
});

test("the envelope's item length counts bytes", () => {
	const event = errorEvent(new TypeError("é is undefined"), {
		kind: "k",
		url: "https://x.test/",
		userAgent: "",
		release: "r",
	});
	const [header, item, payload, rest] = envelopeOf(event).split("\n");
	assert.equal(JSON.parse(header).event_id, event.event_id);
	assert.equal(JSON.parse(item).type, "event");
	assert.equal(JSON.parse(item).length, new TextEncoder().encode(payload).length);
	assert.ok(JSON.parse(item).length > payload.length);
	assert.equal(rest, "");
});

type Sent = { url: string; init?: RequestInit };

async function withSite(status: unknown, answer: Response, run: (sent: Sent[]) => Promise<void>) {
	const sent: Sent[] = [];
	const g = globalThis as Record<string, unknown>;
	const previous = { window: g.window, fetch: g.fetch };
	g.window = { location: { origin: "https://notes.example.test", pathname: "/dashboard/3" } };
	g.fetch = (url: string, init?: RequestInit) => {
		sent.push({ url, init });
		if (url.endsWith("/api/v1/errors")) return Promise.resolve(Response.json(status));
		return Promise.resolve(answer.clone());
	};
	resetErrorReports();
	try {
		await run(sent);
	} finally {
		g.window = previous.window;
		g.fetch = previous.fetch;
		resetErrorReports();
	}
}

test("nothing is sent while the server does not take the website's reports", async () => {
	await withSite({ web: false, app: true }, new Response("{}"), async (sent) => {
		await sendErrorReport("window-error", new TypeError("x"));
		await sendErrorReport("window-error", new TypeError("y"));
		assert.deepEqual(
			sent.map((s) => s.url),
			["/api/v1/errors"],
			"the status is asked once, and nothing else"
		);
	});
});

test("with the server taking them, an envelope goes to the relay without cookies", async () => {
	await withSite({ web: true, app: false }, new Response("{}"), async (sent) => {
		await sendErrorReport("error-boundary", new TypeError("x is undefined"));
		assert.equal(sent.length, 2);
		const post = sent[1];
		assert.equal(post.url, "/api/v1/errors/web");
		assert.equal(post.init?.method, "POST");
		assert.equal(post.init?.credentials, "omit");
		assert.deepEqual(post.init?.headers, { "Content-Type": "application/x-sentry-envelope" });
		const event = JSON.parse(String(post.init?.body).split("\n")[2]);
		assert.equal(event.request.url, "https://notes.example.test/dashboard/3");
		assert.equal(event.logger, "error-boundary");
		assert.equal(event.exception.values[0].value, "x is undefined");
	});
});

test("a refusal pauses sending for its Retry-After", async () => {
	const refused = new Response("{}", { status: 429, headers: { "Retry-After": "600" } });
	await withSite({ web: true }, refused, async (sent) => {
		await sendErrorReport("window-error", new TypeError("a"));
		await sendErrorReport("window-error", new TypeError("b"));
		assert.deepEqual(
			sent.map((s) => s.url),
			["/api/v1/errors", "/api/v1/errors/web"],
			"the second report waits out the pause"
		);
	});
});

test("an unreachable server means no reports, and no error", async () => {
	const g = globalThis as Record<string, unknown>;
	const previous = { window: g.window, fetch: g.fetch };
	g.window = { location: { origin: "https://notes.example.test", pathname: "/" } };
	g.fetch = () => Promise.reject(new TypeError("Failed to fetch"));
	resetErrorReports();
	try {
		await sendErrorReport("window-error", new Error("x"));
	} finally {
		g.window = previous.window;
		g.fetch = previous.fetch;
		resetErrorReports();
	}
});
