"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { cacheKeys } from "@/lib/query-client/cache-keys";
import { queryClient } from "@/lib/query-client/client";
import { emailImapApi, type NewEmailImapAccount } from "../api/email-imap-api";
import { jmapMailApi, type NewJmapAccount } from "../api/jmap-mail-api";
import { type Mailbox, mergeMailboxes } from "../lib/mailboxes";

/**
 * Every change to a mailbox re-reads both lists and the connectors list: the
 * first IMAP mailbox makes the account's mail connection, the chat's
 * composer lists connections, and a test records its result on the row.
 * The mail keys sit under the connectors list's key, so one call does all.
 */
function refreshAll() {
	return queryClient.invalidateQueries({ queryKey: cacheKeys.connectors.all() });
}

/** What a test answered, in one shape for both kinds. */
export type MailboxTestOutcome = { ok: true; folders: number } | { ok: false; message: string };

/**
 * The account's mailboxes, JMAP and IMAP as one list, and what can be done
 * with them. The two lists are read in parallel; either failing leaves the
 * other shown (`failed` says one could not be read).
 */
export function useMailboxes() {
	const jmap = useQuery({ queryKey: cacheKeys.connectors.mail.jmap(), queryFn: jmapMailApi.list });
	const imap = useQuery({ queryKey: cacheKeys.connectors.mail.imap(), queryFn: emailImapApi.list });

	const mailboxes = useMemo(
		() => mergeMailboxes(jmap.data ?? [], imap.data ?? []),
		[jmap.data, imap.data]
	);

	const addJmap = useMutation({
		mutationFn: (account: NewJmapAccount) => jmapMailApi.add(account),
		onSuccess: () => refreshAll(),
	});
	const addImap = useMutation({
		mutationFn: (account: NewEmailImapAccount) => emailImapApi.add(account),
		onSuccess: () => refreshAll(),
	});
	const remove = useMutation({
		mutationFn: (mailbox: Mailbox) =>
			mailbox.kind === "jmap" ? jmapMailApi.remove(mailbox.id) : emailImapApi.remove(mailbox.id),
		onSuccess: () => refreshAll(),
	});
	const test = useMutation({
		mutationFn: async (mailbox: Mailbox): Promise<MailboxTestOutcome> => {
			if (mailbox.kind === "jmap") {
				const result = await jmapMailApi.test(mailbox.id);
				return result.status === "ok"
					? { ok: true, folders: result.mailbox_count ?? 0 }
					: { ok: false, message: result.message ?? "" };
			}
			const result = await emailImapApi.test(mailbox.id);
			return result.status === "ok"
				? { ok: true, folders: result.folder_count ?? 0 }
				: { ok: false, message: result.message ?? "" };
		},
		// Pass or fail, the row now holds the result: read it back.
		onSettled: () => refreshAll(),
	});

	return {
		mailboxes,
		loading: jmap.isPending || imap.isPending,
		failed: jmap.isError || imap.isError,
		addJmap,
		addImap,
		remove,
		test,
	};
}
