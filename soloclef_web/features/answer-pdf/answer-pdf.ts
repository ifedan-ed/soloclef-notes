// "Download as PDF" under a chat answer: the API typesets the saved answer
// (GET /api/v1/threads/{thread}/messages/{message}/pdf, soloclef_assistant/
// answerpdf) with its question as the title, its maths drawn and its
// sources listed, and the browser saves what comes back.

import { authenticatedFetch } from "@/lib/auth-fetch";
import { buildBackendUrl } from "@/lib/env-config";
import { responseFilename } from "@/lib/response-filename";

/** Said when the server's refusal carries no sentence of its own. */
export const PDF_FAILED = "Couldn't make the PDF. Try again.";

/**
 * The route's path. The reader's time zone dates the PDF on the day they
 * saw the answer written, not the server's.
 */
export function answerPdfPath(threadId: number, messageId: number, timeZone?: string): string {
	const path = `/api/v1/threads/${threadId}/messages/${messageId}/pdf`;
	return timeZone ? `${path}?time_zone=${encodeURIComponent(timeZone)}` : path;
}

/** The browser's IANA time zone, if it says one. */
function browserTimeZone(): string | undefined {
	try {
		return Intl.DateTimeFormat().resolvedOptions().timeZone || undefined;
	} catch {
		return undefined;
	}
}

/**
 * The sentence an error envelope carries ("All of your code sandboxes are
 * in use…"), else PDF_FAILED. Only a refusal written for people is passed
 * on: the API's 500 says nothing more useful than this.
 */
export async function refusalSentence(response: Response): Promise<string> {
	try {
		const body = (await response.json()) as { error?: { message?: unknown } };
		const message = body.error?.message;
		if (response.status !== 500 && typeof message === "string" && message.trim()) return message;
	} catch {
		// Not JSON: a proxy's page, or nothing.
	}
	return PDF_FAILED;
}

/**
 * Fetches the answer's PDF and saves it under the name the server gives
 * (the question). Throws an Error whose message can be shown as it is.
 */
export async function downloadAnswerPdf(threadId: number, messageId: number): Promise<void> {
	const response = await authenticatedFetch(
		buildBackendUrl(answerPdfPath(threadId, messageId, browserTimeZone()))
	);
	if (!response.ok) throw new Error(await refusalSentence(response));
	const url = URL.createObjectURL(await response.blob());
	const anchor = document.createElement("a");
	anchor.href = url;
	anchor.download = responseFilename(response.headers.get("content-disposition")) ?? "Answer.pdf";
	document.body.appendChild(anchor);
	anchor.click();
	anchor.remove();
	// Revoked after the click has been handled, not during it.
	window.setTimeout(() => URL.revokeObjectURL(url), 0);
}
