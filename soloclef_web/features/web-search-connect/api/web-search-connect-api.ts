import { z } from "zod";
import { baseApiService } from "@/lib/apis/base-api.service";
import { WEB_SEARCH_PROVIDERS, type WebSearchProvider } from "../model/web-search-providers";

/**
 * One provider as the account sees it. `mode` is the deployment's: "server"
 * is the server's own key, connected for everyone and never shown (no mask,
 * nothing to change); "user" is the account's own, with its mask once saved.
 * Never a key.
 */
export const webSearchConnection = z.object({
	provider: z.enum(WEB_SEARCH_PROVIDERS),
	mode: z.enum(["server", "user"]),
	connected: z.boolean(),
	key_mask: z.string().nullable(),
	project_id: z.string().nullable().default(null),
	connected_at: z.string().nullable(),
});
export type WebSearchConnection = z.infer<typeof webSearchConnection>;

const webSearchConnections = z.object({ providers: z.array(webSearchConnection) });

const PATH = "/api/v1/connectors/web-search";

export const webSearchConnectApi = {
	list: async (): Promise<WebSearchConnection[]> =>
		(await baseApiService.get(PATH, webSearchConnections)).providers,

	/**
	 * Saves a key. The server tries it against the provider first, so a
	 * refusal arrives as the provider's verdict in a sentence (thrown).
	 */
	connect: (provider: WebSearchProvider, apiKey: string, projectId?: string) =>
		baseApiService.put(`${PATH}/${provider}`, webSearchConnection, {
			body: projectId === undefined ? { api_key: apiKey } : { api_key: apiKey, project_id: projectId },
		}),

	disconnect: async (provider: WebSearchProvider): Promise<void> => {
		await baseApiService.delete(`${PATH}/${provider}`);
	},
};

/**
 * A provider's row from the list. Undefined while the list is not in, and
 * null when the server does not offer the provider at all (Browserbase
 * switched off): its card is then not shown.
 */
export function connectionOf(
	list: WebSearchConnection[] | undefined,
	provider: WebSearchProvider
): WebSearchConnection | null | undefined {
	if (!list) return undefined;
	return list.find((row) => row.provider === provider) ?? null;
}
