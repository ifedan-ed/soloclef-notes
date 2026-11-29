import assert from "node:assert/strict";
import test from "node:test";

import { getAuthErrorDetails } from "@/lib/auth-errors";

// Run with: pnpm exec tsx --test tests/unit/auth-errors/wrong-tries.test.ts

test("the API's wait after wrong passwords is shown in its own words", () => {
	const sentence = "Too many tries. Wait 5 minutes, or use “Forgot password?”.";
	assert.deepEqual(getAuthErrorDetails(sentence), { title: "Too many tries", description: sentence });
});

test("a wrong password is still the plain refusal", () => {
	assert.equal(getAuthErrorDetails("LOGIN_BAD_CREDENTIALS").description, "Wrong email or password.");
});

test("the counter being away reads as the service being unavailable", () => {
	assert.equal(
		getAuthErrorDetails("Signing in is unavailable right now. Try again in a minute.").title,
		"Service unavailable"
	);
});
