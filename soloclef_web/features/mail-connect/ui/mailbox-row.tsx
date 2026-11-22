"use client";

import { useFormatter, useNow, useTranslations } from "next-intl";
import { type FC, useState } from "react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { cn } from "@/lib/utils";
import type { MailboxTestOutcome } from "../hooks/use-mailboxes";
import { type Mailbox, mailboxHealth } from "../lib/mailboxes";

interface MailboxRowProps {
	mailbox: Mailbox;
	onTest: (mailbox: Mailbox) => Promise<MailboxTestOutcome>;
	onRemove: (mailbox: Mailbox) => Promise<unknown>;
	/** Opens the add form filled in for this mailbox: a refused one is fixed by a new password. */
	onReconnect: (mailbox: Mailbox) => void;
}

const KIND_LABEL = { jmap: "JMAP", imap: "IMAP", microsoft: "Microsoft" } as const;

/**
 * One connected mailbox: its name and address, its kind, its last test, and
 * Test and Remove (Remove asks once, in place). A mailbox the server refused
 * offers Reconnect instead of Test, since testing it again would only fail.
 */
export const MailboxRow: FC<MailboxRowProps> = ({ mailbox, onTest, onRemove, onReconnect }) => {
	const t = useTranslations("mail_connect");
	const format = useFormatter();
	// "2 hours ago" is measured from a clock that ticks, so an open dialog
	// does not keep saying "just now".
	const now = useNow({ updateInterval: 60_000 });
	const [testing, setTesting] = useState(false);
	const [confirming, setConfirming] = useState(false);
	const [removing, setRemoving] = useState(false);
	const health = mailboxHealth(mailbox);
	const attention = health.state === "reconnect" || health.state === "failed";

	const statusLine = (() => {
		switch (health.state) {
			case "reconnect":
				return t("status_reconnect");
			case "failed":
				return health.message;
			case "working":
				return t("status_working", { when: format.relativeTime(new Date(health.at), now) });
			case "untested":
				return t("status_untested");
		}
	})();

	const test = async () => {
		setTesting(true);
		try {
			const outcome = await onTest(mailbox);
			if (outcome.ok) toast.success(t("test_passed", { label: mailbox.label }));
			else toast.error(outcome.message || t("test_failed"));
		} catch {
			toast.error(t("test_failed"));
		} finally {
			setTesting(false);
		}
	};

	const remove = async () => {
		setRemoving(true);
		try {
			await onRemove(mailbox);
			toast.success(t("removed", { label: mailbox.label }));
		} catch {
			toast.error(t("remove_failed"));
			setRemoving(false);
			setConfirming(false);
		}
	};

	// The reconnect a Microsoft mailbox needs is Microsoft's sign-in, which
	// the add form offers; every other kind takes a new password there.
	const needsNewSignIn = health.state === "reconnect";

	return (
		<li
			className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center"
			data-testid="mailbox-row"
			data-kind={mailbox.kind}
		>
			<div className="min-w-0 flex-1">
				<div className="flex min-w-0 items-center gap-2">
					<p className="truncate text-sm font-medium">{mailbox.label}</p>
					<Badge variant="secondary" className="shrink-0 px-1.5 py-0 text-[10px] font-medium">
						{KIND_LABEL[mailbox.kind]}
					</Badge>
				</div>
				<p className="truncate text-xs text-muted-foreground">
					{[
						mailbox.label === mailbox.address ? null : mailbox.address,
						mailbox.server,
						// Drafts are made only from a JMAP mailbox that may send.
						mailbox.kind === "jmap" && !mailbox.canSend ? t("read_only") : null,
					]
						.filter(Boolean)
						.join(" · ")}
				</p>
				<p
					className={cn(
						"mt-0.5 flex min-w-0 items-center gap-1.5 text-xs",
						attention ? "text-amber-700 dark:text-amber-400" : "text-muted-foreground"
					)}
					title={statusLine}
				>
					<span
						aria-hidden="true"
						className={cn(
							"size-1.5 shrink-0 rounded-full",
							attention
								? "bg-amber-500"
								: health.state === "working"
									? "bg-emerald-500"
									: "bg-muted-foreground/40"
						)}
					/>
					<span className="truncate">{statusLine}</span>
				</p>
			</div>
			{confirming ? (
				<div className="flex shrink-0 items-center gap-2">
					<Button
						type="button"
						size="sm"
						variant="destructive"
						className="relative"
						onClick={remove}
						disabled={removing}
					>
						<span className={removing ? "opacity-0" : ""}>{t("remove_confirm")}</span>
						{removing && <Spinner size="xs" className="absolute" />}
					</Button>
					<Button
						type="button"
						size="sm"
						variant="ghost"
						onClick={() => setConfirming(false)}
						disabled={removing}
					>
						{t("cancel")}
					</Button>
				</div>
			) : (
				<div className="flex shrink-0 items-center gap-2">
					{needsNewSignIn ? (
						<Button type="button" size="sm" onClick={() => onReconnect(mailbox)}>
							{t("reconnect")}
						</Button>
					) : (
						<Button
							type="button"
							size="sm"
							variant="outline"
							className="relative"
							onClick={test}
							disabled={testing}
						>
							<span className={testing ? "opacity-0" : ""}>{t("test")}</span>
							{testing && <Spinner size="xs" className="absolute" />}
						</Button>
					)}
					<Button
						type="button"
						size="sm"
						variant="ghost"
						className="text-muted-foreground hover:text-destructive"
						onClick={() => setConfirming(true)}
					>
						{t("remove")}
					</Button>
				</div>
			)}
		</li>
	);
};
