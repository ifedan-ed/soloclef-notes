import { z } from "zod";
import { baseApiService } from "@/lib/apis/base-api.service";
import { WEB_SEARCH_PROVIDERS, type WebSearchProvider } from "../model/web-search-providers";

/** Which key an account's calls to a provider use. */
export const KEY_CHOICES = ["server", "own"] as const;
export type KeyChoice = (typeof KEY_CHOICES)[number];

/**
 * One provider as the account sees it. `server_key` says only that the
 * server has a key of its own: nothing of it is ever sent. `own_key` is the
 * account's own key, masked, or null. `uses` is the key the account's calls
 * use now, or null when there is none (not set up).
 */
export const webSearchConnection = z.object({
	provider: z.enum(WEB_SEARCH_PROVIDERS),
	server_key: z.boolean(),
	own_key: z
		.object({
			key_mask: z.string(),
			project_id: z.string().nullable(),
			added_at: z.string(),
		})
		.nullable(),
	uses: z.enum(KEY_CHOICES).nullable(),
});
export type WebSearchConnection = z.infer<typeof webSearchConnection>;

const webSearchConnections = z.object({ providers: z.array(webSearchConnection) });

const PATH = "/api/v1/connectors/web-search";

export const webSearchConnectApi = {
	list: async (): Promise<WebSearchConnection[]> =>
		(await baseApiService.get(PATH, webSearchConnections)).providers,

	/**
	 * Saves the account's own key, which is then the one used. The server
	 * tries it against the provider first, so a refusal arrives as the
	 * provider's verdict in a sentence (thrown).
	 */
	connect: (provider: WebSearchProvider, apiKey: string, projectId?: string) =>
		baseApiService.put(`${PATH}/${provider}`, webSearchConnection, {
			body:
				projectId === undefined ? { api_key: apiKey } : { api_key: apiKey, project_id: projectId },
		}),

	disconnect: async (provider: WebSearchProvider): Promise<void> => {
		await baseApiService.delete(`${PATH}/${provider}`);
	},

	/** Chooses the server's key or the account's own. */
	choose: (provider: WebSearchProvider, uses: KeyChoice) =>
		baseApiService.put(`${PATH}/${provider}/uses`, webSearchConnection, { body: { uses } }),
};

/** A provider's row from the list; undefined while the list is not in. */
export function connectionOf(
	list: WebSearchConnection[] | undefined,
	provider: WebSearchProvider
): WebSearchConnection | null | undefined {
	if (!list) return undefined;
	return list.find((row) => row.provider === provider) ?? null;
}

/** How a provider's card reads: whose key is used, or none. */
export type KeyStatus = { kind: "server" } | { kind: "own"; mask: string } | { kind: "none" };

export function keyStatusOf(connection: WebSearchConnection): KeyStatus {
	if (connection.uses === "server") return { kind: "server" };
	if (connection.uses === "own" && connection.own_key) {
		return { kind: "own", mask: connection.own_key.key_mask };
	}
	return { kind: "none" };
}

/**
 * The choice the Manage dialog opens on: the key in use; else the person's
 * own when they have one (kept with a choice of a server key the server no
 * longer has), or when the server has none (to be added); else the
 * server's.
 */
export function keyChoiceOf(connection: WebSearchConnection): KeyChoice {
	if (connection.uses) return connection.uses;
	if (connection.own_key || !connection.server_key) return "own";
	return "server";
}
