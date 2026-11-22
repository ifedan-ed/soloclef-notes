import assert from "node:assert/strict";
import test from "node:test";

import { toHttpResponseError } from "@/lib/chat/chat-request-errors";
import { retryAfterMs } from "@/lib/http/retry-after";

// Run with: pnpm exec tsx --test tests/unit/http/retry-after.test.ts

test("delta-seconds is read as seconds", () => {
	assert.equal(retryAfterMs("60"), 60_000);
	assert.equal(retryAfterMs(" 0 "), 0);
});

test("an HTTP-date is the time left until it, never negative", () => {
	const now = Date.parse("Sun, 22 Nov 2026 10:00:00 GMT");
	assert.equal(retryAfterMs("Sun, 22 Nov 2026 10:00:30 GMT", now), 30_000);
	assert.equal(retryAfterMs("Sun, 22 Nov 2026 09:00:00 GMT", now), 0);
});

test("anything else is no value at all, not a guess", () => {
	// The rate limiter once sent "1 minute"; parseFloat read it as one second.
	for (const bad of ["1 minute", "1.5", "-3", "60s", "soon", "", null]) {
		assert.equal(retryAfterMs(bad), undefined, String(bad));
	}
});

test("a 429 from the rate limiter waits its Retry-After", async () => {
	const response = new Response(JSON.stringify({ detail: "Too many requests." }), {
		status: 429,
		headers: { "Retry-After": "60" },
	});
	const error = await toHttpResponseError(response);
	assert.equal(error.errorCode, "RATE_LIMITED");
	assert.equal(error.retryAfterMs, 60_000);
});

test("a body's retry_after_ms wins over the header", async () => {
	const response = new Response(JSON.stringify({ retry_after_ms: 250 }), {
		status: 409,
		headers: { "Retry-After": "60" },
	});
	assert.equal((await toHttpResponseError(response)).retryAfterMs, 250);
});
