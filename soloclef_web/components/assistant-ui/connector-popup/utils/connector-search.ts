/**
 * The Connectors page's search, kept pure so it is tested alone.
 *
 * A card is found by its name or by the plain words a person would type for
 * it ("files", "mail", "web"): an empty query finds everything.
 */
export function matchesQuery(query: string, words: readonly string[]): boolean {
	const needle = query.trim().toLowerCase();
	if (!needle) return true;
	return words.some((word) => word.toLowerCase().includes(needle));
}

/**
 * A connection's name as a card shows it. Names are stored as
 * "Base name - identifier" (e.g. "Google Drive - ada@example.org"); the
 * identifier is what tells two apart.
 */
export function connectorDisplayName(fullName: string): string {
	const separator = fullName.indexOf(" - ");
	return separator === -1 ? fullName : fullName.substring(separator + 3);
}
