"use client";

import { ArrowLeft } from "lucide-react";
import { useTranslations } from "next-intl";
import { useCallback, useState } from "react";
import { ConnectorCard } from "@/components/assistant-ui/connector-popup/components/connector-card";
import { Button } from "@/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
} from "@/components/ui/dialog";
import { Spinner } from "@/components/ui/spinner";
import { EnumConnectorName } from "@/contracts/enums/connector";
import { useMailboxes } from "../hooks/use-mailboxes";
import { useMicrosoftMailAvailability } from "../hooks/use-microsoft-mail-availability";
import { useMicrosoftMailConnect } from "../hooks/use-microsoft-mail-connect";
import { useMicrosoftMailReturn } from "../hooks/use-microsoft-mail-return";
import { type Mailbox, mailboxMatches, needingAttention } from "../lib/mailboxes";
import { AddMailboxForm, type AddMailboxPreset } from "./add-mailbox-form";
import { MailboxRow } from "./mailbox-row";

/** The words the page's search finds the Mail card by, beside its name. */
export const MAIL_SEARCH_TERMS = [
	"mail",
	"email",
	"mailbox",
	"inbox",
	"jmap",
	"imap",
	"microsoft",
	"outlook",
];

/**
 * Mail on the Connectors page: one card for every mailbox, however each
 * signs in (JMAP or IMAP, or Microsoft's sign-in, which is IMAP underneath).
 * The card opens one dialog: the mailboxes with Test and Remove, and Add
 * mailbox, where the kind is chosen. With no mailbox yet it opens straight
 * on the form.
 */
export function MailConnectorCard({ query = "" }: { query?: string }) {
	const t = useTranslations("mail_connect");
	const { mailboxes, loading, failed, addJmap, addImap, remove, test } = useMailboxes();
	const microsoftConfigured = useMicrosoftMailAvailability();
	const { start: connectMicrosoft, starting: connectingMicrosoft } = useMicrosoftMailConnect();
	const [open, setOpen] = useState(false);
	// null: the list. A preset: the add form, filled in for a reconnect.
	const [adding, setAdding] = useState<AddMailboxPreset | null>(null);

	const showReturned = useCallback(() => {
		setOpen(true);
		setAdding(null);
	}, []);
	useMicrosoftMailReturn(showReturned);

	const attention = needingAttention(mailboxes);
	const count = mailboxes.length;
	const empty = !loading && count === 0;
	const showForm = adding !== null || empty;

	const openDialog = () => {
		setAdding(null);
		setOpen(true);
	};

	const reconnect = (mailbox: Mailbox) => {
		if (mailbox.kind === "microsoft") {
			void connectMicrosoft(mailbox.id);
			return;
		}
		setAdding({
			kind: mailbox.kind,
			address: mailbox.address,
			label: mailbox.label,
			server: mailbox.kind === "jmap" ? `https://${mailbox.server}` : mailbox.server.split(":")[0],
			port: mailbox.kind === "imap" ? Number(mailbox.server.split(":")[1]) || 993 : undefined,
		});
	};

	// The page's search: a mailbox's own name or address finds the card too.
	if (
		query.trim() &&
		!MAIL_SEARCH_TERMS.some((term) => term.includes(query.trim().toLowerCase())) &&
		!t("title").toLowerCase().includes(query.trim().toLowerCase()) &&
		!mailboxes.some((mailbox) => mailboxMatches(mailbox, query))
	) {
		return null;
	}

	return (
		<>
			<ConnectorCard
				testId="mail-connector-card"
				title={t("title")}
				connectorType={EnumConnectorName.EMAIL_IMAP_CONNECTOR}
				status={
					loading
						? t("loading")
						: attention > 0
							? t("status_attention", { count: attention })
							: count > 0
								? t("status_count", { count })
								: t("status_none")
				}
				tone={loading ? "muted" : attention > 0 ? "attention" : count > 0 ? "connected" : "muted"}
				actionLabel={count > 0 ? t("manage") : t("connect")}
				onAction={loading ? undefined : openDialog}
			/>
			<Dialog open={open} onOpenChange={setOpen}>
				<DialogContent
					className="max-h-[calc(100dvh-2rem)] w-[calc(100%-1.5rem)] grid-cols-[minmax(0,1fr)] gap-5 overflow-y-auto sm:max-w-xl"
					data-testid="mail-dialog"
				>
					<DialogHeader className="pr-8 text-left">
						<DialogTitle className="flex items-center gap-2">
							{showForm && !empty && (
								<Button
									type="button"
									variant="ghost"
									size="icon"
									className="-ml-2 size-8"
									onClick={() => setAdding(null)}
									aria-label={t("back")}
								>
									<ArrowLeft className="size-4" />
								</Button>
							)}
							{showForm ? t("add_title") : t("title")}
						</DialogTitle>
						<DialogDescription className="sr-only">{t("dialog_description")}</DialogDescription>
					</DialogHeader>

					{loading ? (
						<div className="flex justify-center py-6">
							<Spinner size="sm" />
						</div>
					) : showForm ? (
						<AddMailboxForm
							// A new preset is a new form: no field kept from the last one.
							key={adding ? `${adding.kind}:${adding.address ?? ""}` : "new"}
							preset={adding ?? undefined}
							microsoftConfigured={microsoftConfigured}
							onAddJmap={addJmap.mutateAsync}
							onAddImap={addImap.mutateAsync}
							onConnectMicrosoft={() => connectMicrosoft()}
							connectingMicrosoft={connectingMicrosoft}
							onAdded={() => setAdding(null)}
							onCancel={empty ? undefined : () => setAdding(null)}
						/>
					) : (
						<div className="flex flex-col gap-4">
							{failed && <p className="text-sm text-destructive">{t("list_failed")}</p>}
							<ul className="divide-y divide-border rounded-lg border border-border px-3">
								{mailboxes.map((mailbox) => (
									<MailboxRow
										key={mailbox.key}
										mailbox={mailbox}
										onTest={test.mutateAsync}
										onRemove={remove.mutateAsync}
										onReconnect={reconnect}
									/>
								))}
							</ul>
							<Button
								type="button"
								variant="outline"
								className="w-full sm:w-fit sm:self-end"
								onClick={() => setAdding({ kind: "jmap" })}
							>
								{t("add_mailbox")}
							</Button>
						</div>
					)}
				</DialogContent>
			</Dialog>
		</>
	);
}
