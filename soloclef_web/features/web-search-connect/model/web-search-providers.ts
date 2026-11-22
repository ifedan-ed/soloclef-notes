import { settingsPath } from "@/lib/dashboard-paths";

/**
 * Exa and Tavily (web search) and Browserbase (the browser for pages drawn
 * by JavaScript) as native connectors. The deployment decides, per
 * provider, whose key it uses (`mode`): the server's own for everyone, shown
 * as provided by the server with nothing to see or change; or each
 * person's own, one key (and for Browserbase its project) checked against
 * the provider before it is saved. The notebook research box and the chat
 * use the same key.
 */
export const WEB_SEARCH_PROVIDERS = ["exa", "tavily", "browserbase"] as const;
export type WebSearchProvider = (typeof WEB_SEARCH_PROVIDERS)[number];

export function isWebSearchProvider(value: unknown): value is WebSearchProvider {
	return typeof value === "string" && (WEB_SEARCH_PROVIDERS as readonly string[]).includes(value);
}

export interface WebSearchProviderInfo {
	title: string;
	/** The catalog's type for the card: its icon, its title and its search. */
	connectorType: string;
	/** Where the person makes a key at the provider. */
	keyPage: string;
	/** Browserbase's sessions are opened in a project, which it asks for too. */
	needsProject: boolean;
}

export const WEB_SEARCH_PROVIDER_INFO: Record<WebSearchProvider, WebSearchProviderInfo> = {
	exa: {
		title: "Exa",
		connectorType: "EXA_WEB_SEARCH",
		keyPage: "https://dashboard.exa.ai/api-keys",
		needsProject: false,
	},
	tavily: {
		title: "Tavily",
		connectorType: "TAVILY_WEB_SEARCH",
		keyPage: "https://app.tavily.com/home",
		needsProject: false,
	},
	browserbase: {
		title: "Browserbase",
		connectorType: "BROWSERBASE",
		keyPage: "https://www.browserbase.com/settings",
		needsProject: true,
	},
};

/**
 * The connectors page with one provider's card opened for its key: where
 * "Not connected" in the research box leads. A query marker rather than
 * in-memory state, so it survives a reload and works from a new tab.
 */
export const CONNECT_PARAM = "connect";

export function webSearchConnectPath(provider: WebSearchProvider): string {
	return `${settingsPath("connectors")}?${CONNECT_PARAM}=${provider}`;
}

/** The provider the address asks to connect, or null. */
export function providerToConnect(params: URLSearchParams): WebSearchProvider | null {
	const asked = params.get(CONNECT_PARAM);
	return isWebSearchProvider(asked) ? asked : null;
}

/**
 * The research box's status is per notebook (["notebooks", id,
 * "research-sources"]); a key added or removed changes every notebook's.
 */
export function isResearchSourcesKey(queryKey: readonly unknown[]): boolean {
	return queryKey[0] === "notebooks" && queryKey[2] === "research-sources";
}
