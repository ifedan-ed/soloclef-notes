/**
 * What an API key may do, as the API stores it (soloclef_api/internal/
 * apikeyscopes): a level, and below full access the tool groups the key may
 * use. The group names are the API's; the labels are what the settings page
 * shows.
 */

export type KeyAccess = "all" | "read" | "write";

export type KeyTool =
	| "notes_search"
	| "documents_read"
	| "pubmed"
	| "arxiv"
	| "preprints"
	| "documents_write";

interface ToolGroup {
	tool: KeyTool;
	label: string;
	/** Changes documents: offered only to a read-and-write key. */
	writes: boolean;
}

/** Every group, in the order the page lists them. */
export const toolGroups: readonly ToolGroup[] = [
	{ tool: "notes_search", label: "Notes search", writes: false },
	{ tool: "documents_read", label: "List and read documents", writes: false },
	{ tool: "pubmed", label: "PubMed", writes: false },
	{ tool: "arxiv", label: "arXiv", writes: false },
	{ tool: "preprints", label: "medRxiv and bioRxiv", writes: false },
	{ tool: "documents_write", label: "Add, edit and delete documents", writes: true },
];

export const accessOptions: readonly { value: KeyAccess; label: string }[] = [
	{ value: "all", label: "All access" },
	{ value: "read", label: "Read only" },
	{ value: "write", label: "Read and write" },
];

/** The groups a key at this level may be given. */
export function groupsFor(access: KeyAccess): readonly ToolGroup[] {
	if (access === "all") return [];
	return toolGroups.filter((group) => access === "write" || !group.writes);
}

/**
 * The scope a create sends: the chosen groups that fit the level, in the
 * page's order. Groups ticked under another level and no longer offered are
 * dropped rather than sent and refused.
 */
export function scopeToSend(access: KeyAccess, chosen: ReadonlySet<KeyTool>) {
	const tools = groupsFor(access)
		.map((group) => group.tool)
		.filter((tool) => chosen.has(tool));
	return { access, tools };
}

/** Whether the create may be sent: a limited key needs a group. */
export function scopeIsComplete(access: KeyAccess, chosen: ReadonlySet<KeyTool>): boolean {
	return access === "all" || scopeToSend(access, chosen).tools.length > 0;
}

/** One line for the key list: "All access", or the level and its groups. */
export function scopeSummary(access: string, tools: readonly string[]): string {
	if (access === "all") return "All access";
	const level = accessOptions.find((option) => option.value === access)?.label ?? access;
	const names = tools.map((tool) => toolGroups.find((group) => group.tool === tool)?.label ?? tool);
	return names.length > 0 ? `${level}: ${names.join(", ")}` : level;
}
