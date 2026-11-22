import { z } from "zod";
import { baseApiService } from "@/lib/apis/base-api.service";

/**
 * A mailbox on a JMAP server, as the API shows it. These fields are the
 * whole shape: zod drops anything else, so even a server that regressed and
 * sent an app password back would not put it in page state.
 */
export const jmapAccountSchema = z.object({
	id: z.string(),
	label: z.string(),
	server_url: z.string(),
	username: z.string(),
	/** The account may send, and then only after the person's confirmation. */
	can_send: z.boolean(),
	/** The server refused the stored app password: add it again with a new one. */
	needs_reconnect: z.boolean(),
	/** When it last signed in for a test or its add; null: never. */
	last_tested_at: z.string().nullable().default(null),
	/** Why that failed; null for a pass. */
	last_test_error: z.string().nullable().default(null),
	created_at: z.string().nullable(),
});
export type JmapAccount = z.infer<typeof jmapAccountSchema>;

export const jmapTestResultSchema = z.object({
	status: z.enum(["ok", "error"]),
	mailbox_count: z.number().nullable(),
	can_send: z.boolean().nullable(),
	message: z.string().nullable(),
});
export type JmapTestResult = z.infer<typeof jmapTestResultSchema>;

export interface NewJmapAccount {
	/** Empty: the server names it after the username. */
	label?: string;
	server_url: string;
	username: string;
	app_password: string;
}

const base = "/api/v1/connectors/jmap/accounts";

/**
 * JMAP mailboxes, connected with an app password. `add` signs in before it
 * stores anything; the same mailbox added again replaces its password in
 * place. The account is the session's, and no answer holds a password.
 */
export const jmapMailApi = {
	list: () => baseApiService.get(base, z.array(jmapAccountSchema)),
	add: (account: NewJmapAccount) => baseApiService.post(base, jmapAccountSchema, { body: account }),
	remove: (accountId: string) => baseApiService.delete(`${base}/${encodeURIComponent(accountId)}`),
	test: (accountId: string) =>
		baseApiService.post(`${base}/${encodeURIComponent(accountId)}/test`, jmapTestResultSchema),
};
