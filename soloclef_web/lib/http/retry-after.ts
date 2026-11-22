/**
 * How long a Retry-After header asks to wait, in milliseconds, or undefined
 * when the header is missing or not a valid value.
 *
 * RFC 9110 allows two forms and nothing else: delta-seconds (digits only,
 * "60") or an HTTP-date. The check is strict on purpose: a lenient parse such
 * as parseFloat reads "1 minute" as one second, so a malformed header turned
 * into a retry storm instead of being ignored.
 */
export function retryAfterMs(header: string | null, now: number = Date.now()): number | undefined {
	const value = header?.trim();
	if (!value) return undefined;
	if (/^\d+$/.test(value)) return Number(value) * 1000;
	// An HTTP-date always names a weekday and "GMT"; requiring the latter keeps
	// Date.parse's looser formats (and stray numbers) out.
	if (!/GMT$/.test(value)) return undefined;
	const at = Date.parse(value);
	return Number.isNaN(at) ? undefined : Math.max(0, at - now);
}
