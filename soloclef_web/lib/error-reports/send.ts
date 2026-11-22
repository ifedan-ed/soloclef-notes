/**
 * Sends the page's errors to the collector through the API's relay (POST
 * /api/v1/errors/web), never to the collector itself: the page holds no
 * collector key, because its code is public.
 *
 * Off until the server says it takes them: the first error of a page load
 * asks GET /api/v1/errors once, and while `web` is false nothing is sent.
 * Asking only when there is something to send costs a page that never fails
 * nothing at all. A 429 or 503 from the relay pauses sending for the
 * Retry-After it gives. Called from lib/client-error-report, which already
 * sends each distinct error once and at most a handful a page.
 */
import { APP_VERSION, buildBackendUrl } from "@/lib/env-config";
import { retryAfterMs } from "@/lib/http/retry-after";
import { envelopeOf, errorEvent } from "./envelope";

export const ERROR_REPORTS_STATUS_PATH = "/api/v1/errors";
export const WEB_ERROR_REPORTS_PATH = "/api/v1/errors/web";

/** How long a refusal without a usable Retry-After pauses sending. */
const DEFAULT_PAUSE_MS = 60_000;

let taking: Promise<boolean> | null = null;
let pausedUntil = 0;

/** For tests: forget the server's answer and any pause. */
export function resetErrorReports(): void {
	taking = null;
	pausedUntil = 0;
}

function serverTakesReports(): Promise<boolean> {
	taking ??= fetch(buildBackendUrl(ERROR_REPORTS_STATUS_PATH), { credentials: "omit" })
		.then((response) => (response.ok ? response.json() : null))
		.then((status: unknown) => (status as { web?: unknown } | null)?.web === true)
		// Unreachable, or a server older than the route: send nothing.
		.catch(() => false);
	return taking;
}

const release = `soloclef-web@${(process.env.NEXT_PUBLIC_BUILD_COMMIT || APP_VERSION || "unknown").slice(0, 64)}`;

/** Sends one error, when the server takes them. Never throws. */
export async function sendErrorReport(kind: string, error: unknown): Promise<void> {
	try {
		if (typeof window === "undefined" || Date.now() < pausedUntil) return;
		if (!(await serverTakesReports())) return;
		const event = errorEvent(error, {
			kind,
			url: `${window.location.origin}${window.location.pathname}`,
			userAgent: typeof navigator === "undefined" ? "" : navigator.userAgent,
			release,
		});
		const response = await fetch(buildBackendUrl(WEB_ERROR_REPORTS_PATH), {
			method: "POST",
			// A report names no one: no cookie goes with it.
			credentials: "omit",
			keepalive: true,
			headers: { "Content-Type": "application/x-sentry-envelope" },
			body: envelopeOf(event),
		});
		if (response.status === 429 || response.status === 503) {
			const wait = retryAfterMs(response.headers.get("Retry-After"));
			pausedUntil = Date.now() + (wait && wait > 0 ? wait : DEFAULT_PAUSE_MS);
		}
	} catch {
		// Offline, or the page is closing: the report is lost, nothing else.
	}
}
