import { expect, openNotebook, test } from "./fixtures";

/**
 * The composer's one tools control: every tool the account's chat has
 * (GET /api/v1/agent/tools, assembly.Menu), as switches grouped as the
 * menu groups them, chosen once and kept. A tool switched off stays off
 * after a reload and is named in the next message's `disabled_tools`; no
 * message carries a per-message pick (`preferred_tool`). The + menu has no
 * second tools list. Set E2E_SCREENSHOT_DIR to keep the composer's and the
 * menu's pictures at the project's width.
 */

const SHOTS = process.env.E2E_SCREENSHOT_DIR;

test("tools are chosen once, several at a time, and kept", async ({
	page,
	notebook,
	isPhone,
}, testInfo) => {
	const listed = await page.request.get("/api/v1/agent/tools");
	expect(listed.ok()).toBe(true);
	const tools = (await listed.json()) as { name: string; group?: string }[];
	expect(tools.map((tool) => tool.name)).toEqual(
		expect.arrayContaining(["search_knowledge_base", "pubmed_search", "web_crawl"])
	);

	// The width a laptop commonly has, for the pictures.
	if (!isPhone) await page.setViewportSize({ width: 1366, height: 800 });
	await openNotebook(page, notebook.id, "Chat");
	const root = page.locator(".aui-composer-root");
	const pill = root.getByRole("button", { name: "Choose the assistant's tools" });
	await expect(pill).toBeVisible();
	if (SHOTS) await page.screenshot({ path: `${SHOTS}/composer-${testInfo.project.name}.png` });

	await pill.click();
	const menu = isPhone ? page.getByRole("dialog") : page.getByRole("menu");
	for (const heading of ["Your sources", "Research papers", "Web"]) {
		await expect(menu.getByText(heading, { exact: true })).toBeVisible();
	}
	if (SHOTS) {
		// After the menu's opening animation, so the picture is the menu at rest.
		await page.waitForTimeout(400);
		await page.screenshot({ path: `${SHOTS}/tools-menu-${testInfo.project.name}.png` });
	}

	// Two switched off in one visit: the menu stays open between them.
	if (isPhone) {
		await menu.getByRole("switch", { name: "Search arXiv" }).click();
		await menu.getByRole("switch", { name: "Read web pages" }).click();
	} else {
		await menu.getByRole("menuitemcheckbox", { name: "Search arXiv" }).click();
		await menu.getByRole("menuitemcheckbox", { name: "Read web pages" }).click();
	}
	await expect(menu).toBeVisible();
	await page.keyboard.press("Escape");

	// Kept across a reload: the choice is made once, not per message.
	await page.reload();
	await root.getByRole("button", { name: "Choose the assistant's tools" }).click();
	const reopened = isPhone ? page.getByRole("dialog") : page.getByRole("menu");
	const arxiv = isPhone
		? reopened.getByRole("switch", { name: "Search arXiv" })
		: reopened.getByRole("menuitemcheckbox", { name: "Search arXiv" });
	await expect(arxiv).toHaveAttribute("aria-checked", "false");
	await page.keyboard.press("Escape");

	// The next message names what is off and picks nothing.
	const sent = page.waitForRequest((request) => request.url().endsWith("/api/v1/new_chat"));
	await root.locator("[contenteditable=true]").first().fill("What do my sources say about tides?");
	await page.keyboard.press("Enter");
	const body = (await sent).postDataJSON() as Record<string, unknown>;
	expect(body.disabled_tools).toEqual(expect.arrayContaining(["arxiv_search", "web_crawl"]));
	expect("preferred_tool" in body).toBe(false);

	// One tools list: the + menu has none of its own.
	await root.getByRole("button", { name: "Upload files and more" }).first().click();
	await expect(page.getByText("Manage tools")).toHaveCount(0);
	await page.keyboard.press("Escape");

	// Leave the account's switches as they were for the other journeys.
	await page.evaluate(() => localStorage.removeItem("soloclef-disabled-tools"));
});
