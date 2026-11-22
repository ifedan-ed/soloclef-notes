/**
 * One error as a Sentry envelope (https://develop.sentry.dev/sdk/envelopes/),
 * the format the API's relay forwards to the collector
 * (soloclef_api/internal/errorrelay). Built here rather than by a Sentry SDK:
 * it is all the page needs, it costs the bundle nothing, and there is no SDK
 * behaviour (sessions, tracing, breadcrumbs of what was clicked) to switch
 * off.
 *
 * What goes: the error's type, where it happened (its stack), the page's
 * path without its query, the browser (User-Agent) and the build. Its message
 * goes only when the JavaScript engine wrote it about the code (a TypeError,
 * a ReferenceError…): any other message can quote what someone typed or
 * read. The relay scrubs again whatever arrives.
 */
import { type StackFrame, stackFrames } from "./stack-frames";

/** Errors whose message the engine writes about the code, never about content. */
const ENGINE_ERRORS = new Set(["TypeError", "ReferenceError", "RangeError", "SyntaxError"]);
const MAX_MESSAGE = 300;

export interface ErrorEvent {
	event_id: string;
	timestamp: number;
	platform: "javascript";
	level: "error";
	logger: string;
	release: string;
	tags: Record<string, string>;
	request: { url: string; headers: { "User-Agent": string } };
	exception: { values: { type: string; value: string; stacktrace?: { frames: StackFrame[] } }[] };
}

export interface ErrorPlace {
	/** Which hook caught it ("window-error", "error-boundary", …). */
	kind: string;
	/** The page's origin and path, no query or fragment. */
	url: string;
	userAgent: string;
	release: string;
}

function eventId(): string {
	const bytes = new Uint8Array(16);
	crypto.getRandomValues(bytes);
	return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/** The error's type and, for an engine error, its message. */
export function errorTitle(error: unknown): { type: string; value: string } {
	if (!error || typeof error !== "object")
		return { type: typeof error === "string" ? "Error" : "Thrown value", value: "" };
	const name = (error as { name?: unknown }).name;
	const type = typeof name === "string" && name ? name.slice(0, 100) : "Error";
	const message = (error as { message?: unknown }).message;
	const value =
		ENGINE_ERRORS.has(type) && typeof message === "string" ? message.slice(0, MAX_MESSAGE) : "";
	return { type, value };
}

export function errorEvent(error: unknown, place: ErrorPlace, now = Date.now()): ErrorEvent {
	const { type, value } = errorTitle(error);
	const stack =
		error && typeof error === "object" ? (error as { stack?: unknown }).stack : undefined;
	const frames = stackFrames(typeof stack === "string" ? stack : undefined);
	return {
		event_id: eventId(),
		timestamp: now / 1000,
		platform: "javascript",
		level: "error",
		logger: place.kind,
		release: place.release,
		tags: { kind: place.kind },
		request: {
			url: place.url.split(/[?#]/, 1)[0] ?? "",
			headers: { "User-Agent": place.userAgent },
		},
		exception: { values: [{ type, value, ...(frames.length ? { stacktrace: { frames } } : {}) }] },
	};
}

/** The event in its envelope: a header line, the item's line, the event. */
export function envelopeOf(event: ErrorEvent, now = Date.now()): string {
	const payload = JSON.stringify(event);
	const header = JSON.stringify({ event_id: event.event_id, sent_at: new Date(now).toISOString() });
	// The length is in bytes: a message or a file name can hold non-ASCII.
	const item = JSON.stringify({ type: "event", length: new TextEncoder().encode(payload).length });
	return `${header}\n${item}\n${payload}\n`;
}
