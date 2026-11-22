"use client";

import type { FC, ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { getConnectorIcon } from "@/contracts/enums/connectorIcons";
import { cn } from "@/lib/utils";

/**
 * How a card's one status line reads: connected things carry a green dot so
 * they are found at a glance, a connection that needs the person carries an
 * amber one, and everything else is plain muted text.
 */
export type ConnectorCardTone = "connected" | "attention" | "busy" | "muted";

export interface ConnectorCardProps {
	title: string;
	/** The connector type the icon is drawn from (getConnectorIcon). */
	connectorType: string;
	/** One short line under the name. */
	status: string;
	tone?: ConnectorCardTone;
	/** The card's one action; none for a card with nothing to do (built in by the server). */
	actionLabel?: string;
	onAction?: () => void;
	/** A connected card's action is quieter than a Connect. */
	actionVariant?: "default" | "outline";
	pending?: boolean;
	/** Stable hook for the end-to-end tests. */
	testId?: string;
	/** Something the card shows below itself while it works, such as a sign-in in progress. */
	children?: ReactNode;
}

/**
 * One connector on the Connectors page: icon, name, one status line, one
 * action. Every connector uses it, so the page reads as one list and a card
 * never grows an explanation of its own (the action opens a dialog for that).
 */
export const ConnectorCard: FC<ConnectorCardProps> = ({
	title,
	connectorType,
	status,
	tone = "muted",
	actionLabel,
	onAction,
	actionVariant = tone === "connected" || tone === "attention" ? "outline" : "default",
	pending = false,
	testId,
	children,
}) => (
	<div
		data-testid={testId}
		data-tone={tone}
		className="flex flex-col gap-3 rounded-xl border border-border bg-card p-4 shadow-xs transition-colors hover:border-foreground/15"
	>
		<div className="flex items-center gap-3">
			<span className="flex size-10 shrink-0 items-center justify-center rounded-lg border border-border/60 bg-muted/40">
				{getConnectorIcon(connectorType, "size-5")}
			</span>
			<div className="min-w-0 flex-1">
				<p className="truncate text-sm font-medium leading-5">{title}</p>
				<p
					className={cn(
						"flex min-w-0 items-center gap-1.5 text-xs leading-5",
						tone === "attention" ? "text-amber-700 dark:text-amber-400" : "text-muted-foreground"
					)}
				>
					{tone === "connected" && (
						<span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-emerald-500" />
					)}
					{tone === "attention" && (
						<span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-amber-500" />
					)}
					{tone === "busy" && <Spinner size="xs" className="shrink-0" />}
					<span className="truncate">{status}</span>
				</p>
			</div>
			{actionLabel && (
				<Button
					type="button"
					size="sm"
					variant={actionVariant}
					className="relative shrink-0"
					onClick={onAction}
					disabled={pending || !onAction}
				>
					<span className={pending ? "opacity-0" : ""}>{actionLabel}</span>
					{pending && <Spinner size="xs" className="absolute" />}
				</Button>
			)}
		</div>
		{children}
	</div>
);
