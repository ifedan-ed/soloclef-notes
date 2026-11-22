"use client";

import type { ToolCallMessagePartProps } from "@assistant-ui/react";
import {
	CalendarDaysIcon,
	ChevronRightIcon,
	ContactIcon,
	ExternalLinkIcon,
	NotebookTextIcon,
} from "lucide-react";
import { useState } from "react";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { cn } from "@/lib/utils";
import {
	itemWhen,
	type NextcloudCardData,
	type NextcloudCardItem,
	nextcloudCardSummary,
	parseNextcloudCard,
} from "../nextcloud-pim-card";

/** Shown open up to this many rows; a longer list starts folded. */
const OPEN_ROWS = 5;

function KindIcon({ kind }: { kind: string }) {
	const className = "size-3.5 shrink-0 text-muted-foreground";
	if (kind.startsWith("contact")) return <ContactIcon className={className} aria-hidden />;
	if (kind.startsWith("note")) return <NotebookTextIcon className={className} aria-hidden />;
	return <CalendarDaysIcon className={className} aria-hidden />;
}

function Row({ entry }: { entry: NextcloudCardItem }) {
	const when = itemWhen(entry);
	return (
		<li className="flex min-w-0 flex-col gap-0.5 px-4 py-2">
			<span className="truncate text-sm" title={entry.title}>
				{entry.title}
			</span>
			{when || entry.where ? (
				<span className="flex min-w-0 flex-wrap gap-x-2 text-xs text-muted-foreground">
					{when ? <span className="tabular-nums">{when}</span> : null}
					{entry.where ? <span className="truncate">{entry.where}</span> : null}
				</span>
			) : null}
		</li>
	);
}

/** A change made: one line, and a link to it in Nextcloud. */
function ChangeCard({ data }: { data: NextcloudCardData }) {
	const change = data.change;
	if (!change) return null;
	return (
		<div className="my-4 flex w-full max-w-lg items-center gap-2 overflow-hidden rounded-xl border bg-card px-4 py-2.5">
			<KindIcon kind={change.kind} />
			<span className="min-w-0 flex-1 truncate text-sm">
				{nextcloudCardSummary(data)}
				<span className="text-muted-foreground">: {change.title}</span>
			</span>
			{change.link ? (
				<a
					href={change.link}
					target="_blank"
					rel="noopener noreferrer"
					className="flex shrink-0 items-center gap-1 text-xs text-muted-foreground hover:text-foreground"
				>
					Open
					<ExternalLinkIcon className="size-3" aria-hidden />
				</a>
			) : null}
		</div>
	);
}

/** What one read found: a line, and the rows under it. */
export function NextcloudResultCard({ data }: { data: NextcloudCardData }) {
	const [open, setOpen] = useState(data.items.length <= OPEN_ROWS);
	if (data.kind === "change") return <ChangeCard data={data} />;
	const empty = data.items.length === 0;
	return (
		<Collapsible
			open={open && !empty}
			onOpenChange={setOpen}
			className="my-4 w-full max-w-lg overflow-hidden rounded-xl border bg-card"
		>
			<CollapsibleTrigger
				disabled={empty}
				className="flex w-full items-center gap-2 px-4 py-2.5 text-left transition-colors enabled:hover:bg-accent focus-visible:bg-accent focus-visible:outline-none"
			>
				<KindIcon kind={data.kind} />
				<span className="min-w-0 flex-1 truncate text-sm">{nextcloudCardSummary(data)}</span>
				{empty ? null : (
					<ChevronRightIcon
						className={cn(
							"size-4 shrink-0 text-muted-foreground transition-transform",
							open && "rotate-90"
						)}
						aria-hidden
					/>
				)}
			</CollapsibleTrigger>
			<CollapsibleContent>
				<ul className="divide-y border-t">
					{data.items.map((entry, index) => (
						// Two occurrences of one series share a title; the list is fixed once the call ended.
						// biome-ignore lint/suspicious/noArrayIndexKey: see above
						<Row key={index} entry={entry} />
					))}
				</ul>
			</CollapsibleContent>
		</Collapsible>
	);
}

/**
 * A Nextcloud contact, calendar or notes tool in an answer. It draws only a
 * finished call whose result is the card payload (isBodyTool); anything else
 * stays in the turn's trace.
 */
export function NextcloudToolUI({
	result,
}: ToolCallMessagePartProps<Record<string, unknown>, unknown>) {
	const data = parseNextcloudCard(result);
	if (!data) return null;
	return <NextcloudResultCard data={data} />;
}
