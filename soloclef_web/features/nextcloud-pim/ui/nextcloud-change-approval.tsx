"use client";

import { useQuery } from "@tanstack/react-query";
import { AlertCircleIcon } from "lucide-react";
import { TextShimmerLoader } from "@/components/prompt-kit/loader";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { getToolDisplayName, getToolIcon } from "@/contracts/enums/toolIcons";
import {
	type InterruptResult,
	isInterruptResult,
	useHitlDecision,
	useHitlPhase,
	usePendingInterrupt,
} from "@/features/chat-messages/hitl";
import type { TimelineToolComponent } from "@/features/chat-messages/timeline/tool-registry/types";
import { cn } from "@/lib/utils";
import { getChangePreview } from "../api/nextcloud-preview-api";
import { type ChangePreview, type NextcloudFieldChange, scopeText } from "../nextcloud-pim-card";

/** The server's refusal, worded for the model, as a sentence for the person. */
function sentence(text: string | undefined): string | undefined {
	if (!text) return undefined;
	const capital = text.charAt(0).toUpperCase() + text.slice(1);
	return /[.!?]$/.test(capital) ? capital : `${capital}.`;
}

/** One field: what it is now, struck through, and what it will be. */
function Field({
	change,
	action,
}: {
	change: NextcloudFieldChange;
	action: ChangePreview["action"];
}) {
	return (
		<div className="min-w-0 space-y-1">
			<p className="text-xs font-medium text-muted-foreground">{change.field}</p>
			{change.lines ? (
				<pre className="max-h-64 overflow-auto rounded-lg bg-muted/50 p-2 text-xs whitespace-pre-wrap break-words">
					{change.lines.map((line, index) => (
						<span
							// The lines are fixed for the card's life.
							// biome-ignore lint/suspicious/noArrayIndexKey: see above
							key={index}
							className={cn(
								"block",
								line.op === "+" && "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400",
								line.op === "-" && "bg-destructive/10 text-destructive",
								line.op === "…" && "text-muted-foreground italic"
							)}
						>
							{line.op === "…" ? line.text : `${line.op} ${line.text}`}
						</span>
					))}
				</pre>
			) : (
				<div className="space-y-0.5 text-sm break-words whitespace-pre-wrap">
					{change.before ? (
						<p
							className={cn(
								"text-muted-foreground",
								action !== "delete" && "line-through decoration-muted-foreground/60"
							)}
						>
							{change.before}
						</p>
					) : null}
					{change.after ? <p>{change.after}</p> : null}
					{action === "update" && change.before && !change.after ? (
						<p className="text-xs text-muted-foreground">Removed</p>
					) : null}
				</div>
			)}
		</div>
	);
}

/** What the change will do, as the server worked it out. */
function PreviewBody({ preview }: { preview: ChangePreview }) {
	const scope = scopeText(preview);
	return (
		<div className="space-y-3 px-5 py-4">
			<div className="min-w-0">
				<p className="truncate text-sm font-medium" title={preview.title}>
					{preview.title || "Untitled"}
				</p>
				{preview.where ? (
					<p className="truncate text-xs text-muted-foreground">{preview.where}</p>
				) : null}
			</div>
			{scope ? (
				<p className="rounded-md bg-amber-500/10 px-2 py-1 text-xs text-amber-800 dark:text-amber-300">
					{scope}
				</p>
			) : null}
			{preview.repeats ? <p className="text-xs text-muted-foreground">{preview.repeats}</p> : null}
			{(preview.fields ?? []).map((change) => (
				<Field key={change.field} change={change} action={preview.action} />
			))}
			{preview.note ? <p className="text-xs text-muted-foreground">{preview.note}</p> : null}
		</div>
	);
}

function ApprovalView({
	toolName,
	callId,
	interrupt,
}: {
	toolName: string;
	callId: string;
	interrupt: InterruptResult;
}) {
	const { phase, setProcessing, setRejected } = useHitlPhase(interrupt);
	const { dispatch } = useHitlDecision();
	const pending = usePendingInterrupt();
	const threadId = pending?.pendingInterrupts[0]?.threadId;
	const preview = useQuery({
		queryKey: ["nextcloud-change-preview", threadId, callId],
		queryFn: () => getChangePreview(threadId as number, callId),
		// Only while the person decides: afterwards the change is made, or not.
		enabled: phase === "pending" && typeof threadId === "number" && callId !== "",
		staleTime: Number.POSITIVE_INFINITY,
		retry: false,
	});
	const Icon = getToolIcon(toolName);
	const shown = preview.data?.preview;
	const refusal = preview.data?.refusal;
	// Approving what cannot be shown would be approving blind.
	const canApprove = phase === "pending" && !!shown;
	const title = getToolDisplayName(toolName);

	return (
		<div className="my-4 w-full max-w-lg overflow-hidden rounded-2xl border bg-muted/30">
			<div className="flex items-start gap-3 px-5 pt-5 pb-4 select-none">
				<div className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/10">
					<Icon className="size-4 text-primary" aria-hidden />
				</div>
				<div className="min-w-0">
					<p className="text-sm font-semibold">{title}</p>
					{phase === "processing" ? (
						<TextShimmerLoader text="Working" size="sm" />
					) : (
						<p className="text-xs text-muted-foreground">
							{phase === "complete"
								? "Approved"
								: phase === "rejected"
									? "Rejected"
									: "Needs your approval"}
						</p>
					)}
				</div>
			</div>
			{phase === "pending" ? (
				<>
					<div className="mx-5 h-px bg-border/50" />
					{preview.isPending ? (
						<output className="block space-y-2 px-5 py-4" aria-label="Loading the change">
							<Skeleton className="h-4 w-2/3" />
							<Skeleton className="h-3 w-1/3" />
							<Skeleton className="h-10 w-full" />
						</output>
					) : shown ? (
						<PreviewBody preview={shown} />
					) : (
						<div className="flex items-start gap-2 px-5 py-4 text-sm">
							<AlertCircleIcon className="mt-0.5 size-4 shrink-0 text-destructive" aria-hidden />
							<p className="min-w-0 break-words">
								{sentence(refusal) ?? "The change could not be shown."}
							</p>
						</div>
					)}
					<div className="mx-5 h-px bg-border/50" />
					<div className="flex items-center gap-2 px-5 py-4 select-none">
						<Button
							size="sm"
							className="rounded-lg"
							disabled={!canApprove}
							onClick={() => {
								if (!canApprove) return;
								setProcessing();
								dispatch([{ type: "approve" }]);
							}}
						>
							Approve
						</Button>
						<Button
							size="sm"
							variant="ghost"
							className="rounded-lg text-muted-foreground"
							onClick={() => {
								setRejected();
								dispatch([{ type: "reject", message: "User rejected the change." }]);
							}}
						>
							Reject
						</Button>
					</div>
				</>
			) : null}
		</div>
	);
}

/**
 * The approval card of a Nextcloud change (a contact, an event or a note):
 * each field as it is now and as it will be, read by the server from the
 * waiting call itself, and Approve or Reject. There is no "Always allow" and
 * no editing here: each such change asks every time, and a different change
 * is asked for again in the chat.
 */
export const NextcloudChangeApproval: TimelineToolComponent = ({
	toolName,
	toolCallId,
	result,
}) => {
	if (!isInterruptResult(result)) return null;
	const callId = String((result as { tool_call_id?: unknown }).tool_call_id ?? toolCallId ?? "");
	return <ApprovalView toolName={toolName} callId={callId} interrupt={result} />;
};
