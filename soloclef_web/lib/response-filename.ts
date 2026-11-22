/**
 * The file name a response's Content-Disposition gives: the UTF-8 name
 * (`filename*`, which the API always sends beside an ASCII one) when it
 * decodes, else the plain `filename`, else null.
 */
export function responseFilename(disposition: string | null): string | null {
	if (!disposition) return null;
	let fallback: string | null = null;
	for (const part of disposition.split(";").slice(1)) {
		const separator = part.indexOf("=");
		if (separator < 0) continue;
		const name = part.slice(0, separator).trim().toLowerCase();
		const value = part.slice(separator + 1).trim();
		if (name === "filename*") {
			const encoded = value.toLowerCase().startsWith("utf-8''") ? value.slice(7) : value;
			try {
				return decodeURIComponent(encoded);
			} catch {
				continue;
			}
		}
		if (name === "filename") {
			fallback = value.startsWith('"') && value.endsWith('"') ? value.slice(1, -1) : value;
		}
	}
	return fallback;
}
