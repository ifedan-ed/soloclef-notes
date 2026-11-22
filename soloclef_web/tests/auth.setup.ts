import path from "node:path";
import { expect, test as setup } from "@playwright/test";
import { acquireTestToken } from "./helpers/api/auth";

/**
 * One-time authentication for the isolated stack. Mints a token for the
 * seeded e2e user (rate-limit-free /__e2e__/auth/token, desktop-login
 * fallback) and stores it as the `soloclef_session` cookie, so every test in
 * the desktop and phone projects starts signed in.
 */

const authFile = path.join(__dirname, "..", "playwright", ".auth", "user.json");
// The API's session cookie, a fixed name (soloclef_api/internal/config.SessionCookie).
const SESSION_COOKIE_NAME = "soloclef_session";

setup("authenticate", async ({ page, request, baseURL }) => {
	const access_token = await acquireTestToken(request);
	expect(access_token, "Failed to acquire e2e bearer token").toBeTruthy();

	await page.context().addCookies([
		{
			name: SESSION_COOKIE_NAME,
			value: access_token,
			url: baseURL ?? "http://127.0.0.1:3945",
			httpOnly: true,
			sameSite: "Lax",
		},
	]);

	await page.context().storageState({ path: authFile });
});
