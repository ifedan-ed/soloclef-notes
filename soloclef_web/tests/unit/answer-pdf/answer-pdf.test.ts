import assert from "node:assert/strict";
import test from "node:test";
import { answerPdfPath, PDF_FAILED, refusalSentence } from "@/features/answer-pdf/answer-pdf";
import { responseFilename } from "@/lib/response-filename";

// Run with: pnpm exec tsx --test tests/unit/answer-pdf/answer-pdf.test.ts

test("the route names the thread, the answer and the reader's time zone", () => {
	assert.equal(answerPdfPath(7, 102), "/api/v1/threads/7/messages/102/pdf");
	assert.equal(
		answerPdfPath(7, 102, "America/Argentina/Buenos_Aires"),
		"/api/v1/threads/7/messages/102/pdf?time_zone=America%2FArgentina%2FBuenos_Aires"
	);
});

const envelope = (status: number, message: string) =>
	new Response(JSON.stringify({ error: { code: "x", message, status, request_id: "r" } }), {
		status,
		headers: { "Content-Type": "application/json" },
	});

test("a refusal written for people is passed on", async () => {
	const busy = "All of your code sandboxes are in use. Try again in a few minutes.";
	assert.equal(await refusalSentence(envelope(503, busy)), busy);
	assert.equal(await refusalSentence(envelope(404, "Answer not found")), "Answer not found");
});

test("a 500, or a body that is not the envelope, says the plain failure", async () => {
	assert.equal(await refusalSentence(envelope(500, "Internal error, ref 9")), PDF_FAILED);
	assert.equal(
		await refusalSentence(new Response("<html>bad gateway</html>", { status: 502 })),
		PDF_FAILED
	);
	assert.equal(await refusalSentence(envelope(503, "   ")), PDF_FAILED);
});

test("the saved file takes the server's UTF-8 name, else its ASCII one", () => {
	assert.equal(
		responseFilename(
			`attachment; filename="Why cells divide.pdf"; filename*=UTF-8''Pourquoi%20les%20cellules.pdf`
		),
		"Pourquoi les cellules.pdf"
	);
	assert.equal(responseFilename(`attachment; filename="answer.pdf"`), "answer.pdf");
	assert.equal(responseFilename(null), null);
});
