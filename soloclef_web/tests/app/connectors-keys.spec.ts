import fs from "node:fs";
import path from "node:path";
import type { Page, Route, TestInfo } from "@playwright/test";
import { expectNoOverflow } from "../helpers/layout/overflow";
import { expect, test } from "./fixtures";

/**
 * Exa, Tavily and Browserbase on the Connectors page: each card says whose
 * key the account uses, and Manage adds the person's own key or picks
 * between it and the server's.
 *
 * The isolated stack has no server keys and no route to the providers, so
 * the first test runs on the real API as it is there: nothing set up, and a
 * key that cannot be checked is refused at the form. The others answer the
 * list and the choice in the page (page.route) to show the server's key and
 * the person's own side by side, as a deployment with server keys has them.
 */

const PATH = "/dashboard/settings/connectors";
const LIST = /\/api\/v1\/connectors\/web-search$/;
const USES = /\/api\/v1\/connectors\/web-search\/(exa|tavily|browserbase)\/uses$/;

type Row = {
	provider: "exa" | "tavily" | "browserbase";
	server_key: boolean;
	own_key: { key_mask: string; project_id: string | null; added_at: string } | null;
	uses: "server" | "own" | null;
};

/** Where the screenshots are kept for a person to look at. */
function shot(page: Page, info: TestInfo, name: string) {
	const dir = process.env.E2E_SHOTS_DIR;
	const file = dir ? path.join(dir, `${name}.png`) : info.outputPath(`${name}.png`);
	if (dir) fs.mkdirSync(dir, { recursive: true });
	return page.screenshot({ path: file, fullPage: false });
}

/**
 * Answers the list and the choice from `rows`, as the API would: a choice
 * updates the row and the list read after it.
 */
async function answerFrom(page: Page, rows: Row[], chosen: string[]) {
	await page.route(LIST, (route: Route) =>
		route.request().method() === "GET"
			? route.fulfill({ json: { providers: rows } })
			: route.continue()
	);
	await page.route(USES, async (route: Route) => {
		const provider = route.request().url().match(USES)?.[1];
		const uses = (route.request().postDataJSON() as { uses: "server" | "own" }).uses;
		chosen.push(`${provider}:${uses}`);
		const row = rows.find((r) => r.provider === provider);
		if (!row) return route.fulfill({ status: 404 });
		row.uses = uses;
		await route.fulfill({ json: row });
	});
}

async function openConnectors(page: Page) {
	await page.goto(PATH);
	await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
	await expect(page.getByTestId("web-search-card-exa")).toBeVisible();
}

test.describe("connectors: Exa, Tavily and Browserbase keys", () => {
	test("with no key anywhere each is Not set up, and a key that cannot be checked is not saved", async ({
		page,
	}) => {
		await openConnectors(page);
		for (const provider of ["exa", "tavily", "browserbase"]) {
			await expect(page.getByTestId(`web-search-card-${provider}`)).toContainText("Not set up");
		}
		await page.getByTestId("web-search-card-exa").getByRole("button", { name: "Manage" }).click();
		const dialog = page.getByTestId("web-search-dialog-exa");
		// No server key here: nothing to choose, only the person's own key.
		await expect(dialog.getByRole("radio")).toHaveCount(0);
		await dialog.getByRole("button", { name: "Save" }).click();
		await expect(dialog.getByText("Enter the API key")).toBeVisible();
		await dialog.getByLabel("Exa API key").fill("fake-exa-key-0001");
		await dialog.getByRole("button", { name: "Save" }).click();
		// The stack cannot reach Exa: the check fails, and nothing is stored.
		await expect(dialog.getByText("Exa could not be reached. Try again.")).toBeVisible();
		await page.keyboard.press("Escape");
		await expect(page.getByTestId("web-search-card-exa")).toContainText("Not set up");

		await page
			.getByTestId("web-search-card-browserbase")
			.getByRole("button", { name: "Manage" })
			.click();
		await expect(
			page.getByTestId("web-search-dialog-browserbase").getByLabel("Browserbase project ID")
		).toBeVisible();
		await expectNoOverflow(page, "connectors: Browserbase key");
	});

	test("the card says whose key is used, and Manage switches between the two", async ({
		page,
	}, info) => {
		const rows: Row[] = [
			{
				provider: "exa",
				server_key: true,
				own_key: { key_mask: "••••1234", project_id: null, added_at: "2026-11-22T10:00:00Z" },
				uses: "own",
			},
			{ provider: "tavily", server_key: true, own_key: null, uses: "server" },
			{ provider: "browserbase", server_key: false, own_key: null, uses: null },
		];
		const chosen: string[] = [];
		await answerFrom(page, rows, chosen);
		const wide = page.viewportSize()?.width !== 390;
		if (wide) await page.setViewportSize({ width: 1366, height: 900 });
		const width = wide ? 1366 : 390;
		await openConnectors(page);

		const exa = page.getByTestId("web-search-card-exa");
		const tavily = page.getByTestId("web-search-card-tavily");
		await expect(exa).toContainText("Your key ••••1234");
		await expect(tavily).toContainText("This server's key");
		await expect(page.getByTestId("web-search-card-browserbase")).toContainText("Not set up");
		await exa.scrollIntoViewIfNeeded();
		await expectNoOverflow(page, "connectors: key cards");
		await shot(page, info, `connectors-keys-cards-${width}`);

		// Exa: the person's own key is in use; choosing the server's is sent
		// once and the card follows.
		await exa.getByRole("button", { name: "Manage" }).click();
		const dialog = page.getByTestId("web-search-dialog-exa");
		await expect(dialog.getByRole("radio", { name: "My own key" })).toBeChecked();
		await expect(dialog.getByText("••••1234")).toBeVisible();
		await expect(dialog.getByRole("button", { name: "Replace key" })).toBeVisible();
		await expectNoOverflow(page, "connectors: Exa manage");
		await shot(page, info, `connectors-keys-manage-own-${width}`);
		await dialog.getByRole("radio", { name: "This server's key" }).click();
		await expect.poll(() => chosen).toEqual(["exa:server"]);
		await expect(dialog.getByRole("radio", { name: "This server's key" })).toBeChecked();
		// The server's key has nothing to show or change.
		await expect(dialog.getByText("••••1234")).toHaveCount(0);
		await page.keyboard.press("Escape");
		await expect(exa).toContainText("This server's key");

		// Tavily: on the server's key with none of the person's own; picking
		// "My own key" only opens the form, and stores nothing.
		await tavily.getByRole("button", { name: "Manage" }).click();
		const tavilyDialog = page.getByTestId("web-search-dialog-tavily");
		await expect(tavilyDialog.getByRole("radio", { name: "This server's key" })).toBeChecked();
		await expect(tavilyDialog.getByLabel("Tavily API key")).toHaveCount(0);
		await tavilyDialog.getByRole("radio", { name: "My own key" }).click();
		await expect(tavilyDialog.getByLabel("Tavily API key")).toBeVisible();
		await expectNoOverflow(page, "connectors: Tavily add own key");
		await shot(page, info, `connectors-keys-manage-add-${width}`);
		expect(chosen).toEqual(["exa:server"]);
	});
});
