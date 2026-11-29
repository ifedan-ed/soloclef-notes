import fs from "node:fs";
import { assistantMessages, send } from "../helpers/ui/chat";
import { expect, openNotebook, test } from "./fixtures";

/**
 * Under an answer: Download as PDF asks the API for the saved answer's PDF
 * (GET /api/v1/threads/{thread}/messages/{message}/pdf), and Download as
 * Markdown is in the answer's … menu.
 *
 * The API typesets the PDF itself (soloclef_assistant/answerpdf, with the
 * Typst in its image), so the isolated stack makes a real one: it is saved
 * under the question's name and is a PDF. How it looks is tested by
 * answerpdf.
 */
test("an answer's Download as PDF and Download as Markdown", async ({ page, notebook, isPhone }) => {
	await openNotebook(page, notebook.id, "Chat");
	await send(page, "E2E_ANSWER what do my sources say?");
	const answer = assistantMessages(page).last();
	await expect(answer).toContainText("E2E notebook answer", { timeout: 45_000 });

	await answer.hover();
	const pdf = answer.getByRole("button", { name: "Download as PDF" });
	// Enabled once the answer is saved: the PDF is made from its row.
	await expect(pdf).toBeEnabled({ timeout: 15_000 });
	const asked = page.waitForRequest((request) => /\/api\/v1\/threads\/\d+\/messages\/\d+\/pdf\?time_zone=/.test(request.url()));
	const [saved] = await Promise.all([page.waitForEvent("download"), pdf.click()]);
	await asked;
	expect(saved.suggestedFilename()).toBe("E2E_ANSWER what do my sources say.pdf");
	expect(fs.readFileSync(await saved.path()).subarray(0, 5).toString("latin1")).toBe("%PDF-");

	await answer.hover();
	await answer.getByRole("button", { name: "More" }).click();
	const [download] = await Promise.all([
		page.waitForEvent("download"),
		page.getByRole("menuitem", { name: "Download as Markdown" }).click(),
	]);
	expect(download.suggestedFilename()).toBe("response.md");
	expect(fs.readFileSync(await download.path(), "utf8")).toContain("E2E notebook answer");

	// What the row looks like, for a person to look at (not compared).
	if (process.env.ANSWER_PDF_SHOTS) {
		await page.keyboard.press("Escape");
		if (!isPhone) await page.setViewportSize({ width: 1366, height: 900 });
		await answer.hover();
		await pdf.hover();
		await page.waitForTimeout(600);
		await page.screenshot({ path: `${process.env.ANSWER_PDF_SHOTS}/row-${isPhone ? 390 : 1366}.png` });
		await answer.getByRole("button", { name: "More" }).click();
		await page.waitForTimeout(400);
		await page.screenshot({ path: `${process.env.ANSWER_PDF_SHOTS}/menu-${isPhone ? 390 : 1366}.png` });
	}
});
