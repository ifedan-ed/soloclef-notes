"use client";

import { AlarmClock, AlertCircle, ExternalLink } from "lucide-react";
import Link from "next/link";
import { type ReactNode, useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import type { AutomationCreateRequest } from "@/contracts/types/automation.types";
import type {
	AutomationDraft,
	AutomationDraftStatus,
} from "@/contracts/types/automation-draft.types";
import { describeCron } from "@/lib/automations/describe-cron";
import { AUTOSAVE_DELAY_MS, requestToKeep } from "@/lib/automations/draft-autosave";
import {
	type DraftFields,
	draftFieldProblems,
	draftFields,
	requestWithFields,
} from "@/lib/automations/draft-fields";
import { automationPath } from "@/lib/dashboard-paths";
import { cn } from "@/lib/utils";
import { AutomationDraftForm } from "./automation-draft-form";
import { type SaveState, useAutomationDraft } from "./use-automation-draft";

const TITLE: Record<AutomationDraftStatus, string> = {
	pending: "Automation draft",
	created: "Automation created",
	discarded: "Draft discarded",
	superseded: "Draft replaced",
};

const SUBTITLE: Record<AutomationDraftStatus, string> = {
	pending: "Not created yet. Check it, change anything, then create it.",
	created: "It is in your Automations.",
	discarded: "Nothing was saved.",
	superseded: "A newer draft below replaces this one.",
};

function Frame({ children, muted }: { children: ReactNode; muted?: boolean }) {
	return (
		<div
			className={cn(
				"my-4 w-full max-w-lg overflow-hidden rounded-2xl border bg-muted/30",
				muted && "opacity-80"
			)}
			data-testid="automation-draft-card"
		>
			{children}
		</div>
	);
}

const Divider = () => <div className="mx-4 h-px bg-border/50 sm:mx-5" />;

type TriggerLike = { type: string; params: Record<string, unknown> };

/** When a trigger runs, in words: the schedule as the builder describes it, or the folder. */
function whenItRuns(trigger: TriggerLike | undefined, folders: AutomationDraft["folders"]): string {
	if (!trigger) return "No trigger";
	const { params } = trigger;
	if (trigger.type === "schedule" && typeof params.cron === "string") {
		return `${describeCron(params.cron)} (${String(params.timezone ?? "")})`;
	}
	const filter = params.filter as { folder_id?: unknown } | undefined;
	const folder = folders.find((f) => f.id === filter?.folder_id)?.title;
	return folder ? `When a document arrives in ${folder}` : "When an event happens";
}

/**
 * What a settled card shows: for a created draft, the automation as Create
 * saved it (the person may have changed it on the card), else the draft.
 */
function settledSummary(draft: AutomationDraft): { name: string; when: string } | null {
	if (draft.status === "created") {
		return draft.automation
			? {
					name: draft.automation.name,
					when: whenItRuns(draft.automation.triggers[0], draft.folders),
				}
			: null;
	}
	return { name: draft.request.name, when: whenItRuns(draft.request.triggers[0], draft.folders) };
}

/**
 * The card for one automation the chat drafted. It shows the draft the
 * server holds (never the model's arguments), lets the person change every
 * field, and is the only way it becomes an automation: Create sends the
 * edited request through the ordinary create route with the draft's id.
 * Enter does nothing here, so a keystroke meant for the chat box can never
 * create one. The person's edits are kept on the draft as they make them
 * (use-automation-draft.ts, save), so a change asked of the chat afterwards
 * starts from them.
 */
export function AutomationDraftCard({ draftId }: { draftId: string }) {
	const { state, create, discard, save } = useAutomationDraft(draftId);

	if (state.phase === "loading") {
		return (
			<Frame>
				<div className="flex items-center gap-2 px-4 py-4 text-sm text-muted-foreground sm:px-5">
					<Spinner size="sm" />
					Loading the automation draft…
				</div>
			</Frame>
		);
	}
	if (state.phase === "unavailable") {
		return (
			<Frame muted>
				<div className="flex items-center gap-2 px-4 py-4 text-sm text-muted-foreground sm:px-5">
					<AlarmClock className="size-4 shrink-0" aria-hidden />
					This automation draft could not be loaded.
				</div>
			</Frame>
		);
	}

	const { draft, busy, refusal, saving, generation } = state;
	const status = draft.status;
	const summary = settledSummary(draft);
	return (
		<Frame muted={status === "discarded" || status === "superseded"}>
			<div className="flex items-start gap-3 px-4 pt-4 pb-3 select-none sm:px-5">
				<AlarmClock className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
				<div className="min-w-0">
					<p className="text-sm font-semibold text-foreground" data-testid="automation-draft-title">
						{TITLE[status]}
					</p>
					<p className="mt-0.5 text-xs text-muted-foreground">{SUBTITLE[status]}</p>
				</div>
			</div>
			<Divider />
			{status === "pending" ? (
				<PendingDraft
					// A draft changed under the card starts the fields again from it.
					key={generation}
					draft={draft}
					busy={busy}
					refusal={refusal}
					saving={saving}
					onCreate={create}
					onDiscard={discard}
					onSave={save}
				/>
			) : (
				<div className="space-y-1 px-4 py-3 sm:px-5">
					{summary ? (
						<>
							<p className="break-words text-sm font-medium text-foreground">{summary.name}</p>
							<p className="text-xs text-muted-foreground">{summary.when}</p>
						</>
					) : (
						<p className="text-xs text-muted-foreground">The automation was deleted since.</p>
					)}
					{status === "created" && draft.automation_id !== null ? (
						<Link
							href={automationPath(draft.automation_id)}
							className="inline-flex items-center gap-1.5 pt-1 text-xs text-primary hover:underline"
							data-testid="automation-draft-open"
						>
							<ExternalLink className="h-3.5 w-3.5" aria-hidden />
							Open the automation
						</Link>
					) : null}
				</div>
			)}
		</Frame>
	);
}

function PendingDraft({
	draft,
	busy,
	refusal,
	saving,
	onCreate,
	onDiscard,
	onSave,
}: {
	draft: AutomationDraft;
	busy: "create" | "discard" | null;
	refusal: string | null;
	saving: SaveState;
	onCreate: (request: AutomationCreateRequest) => void;
	onDiscard: () => void;
	onSave: (request: AutomationCreateRequest) => void;
}) {
	// The fields the card can edit; null for a draft of another shape, which
	// is shown as it is and created as drafted.
	const initial = useMemo(() => draftFields(draft.request), [draft.request]);
	const [edited, setEdited] = useState<{
		fields: DraftFields | null;
		problems: string[];
		touched: boolean;
	}>(() => ({
		fields: initial,
		problems: initial ? draftFieldProblems(initial) : [],
		touched: false,
	}));
	const request = initial
		? edited.fields
			? requestWithFields(draft.request, edited.fields)
			: null
		: draft.request;
	const blocked = request === null || edited.problems.length > 0;
	// What to keep on the draft, a moment after the person stops changing it.
	const toKeep = initial
		? requestToKeep(draft.request, request, edited.touched, edited.problems)
		: null;
	const keepKey = toKeep ? JSON.stringify(toKeep) : null;
	// biome-ignore lint/correctness/useExhaustiveDependencies: keepKey stands for toKeep's content; a new object of the same content is not a change
	useEffect(() => {
		if (!toKeep || busy !== null) return;
		const timer = setTimeout(() => onSave(toKeep), AUTOSAVE_DELAY_MS);
		return () => clearTimeout(timer);
	}, [keepKey, busy, onSave]);

	return (
		<>
			<div className="px-4 py-4 sm:px-5">
				{initial ? (
					<AutomationDraftForm
						draft={draft}
						initial={initial}
						disabled={busy !== null}
						onChange={(fields, problems) => setEdited({ fields, problems, touched: true })}
					/>
				) : (
					<div className="space-y-1">
						<p className="break-words text-sm font-medium text-foreground">{draft.request.name}</p>
						<p className="text-xs text-muted-foreground">
							{whenItRuns(draft.request.triggers[0], draft.folders)}
						</p>
						<p className="text-xs text-muted-foreground">
							This draft cannot be edited here. To change it, ask in the chat.
						</p>
					</div>
				)}
			</div>
			{(refusal || edited.problems.length > 0) && (
				<div
					role="alert"
					className="mx-4 mb-3 space-y-1 rounded-md bg-destructive/10 px-3 py-2 text-xs text-destructive sm:mx-5"
					data-testid="automation-draft-problems"
				>
					{[...(refusal ? [refusal] : []), ...edited.problems].map((problem) => (
						<p key={problem} className="flex items-start gap-1.5 break-words">
							<AlertCircle className="mt-0.5 h-3 w-3 shrink-0" aria-hidden />
							{problem}
						</p>
					))}
				</div>
			)}
			<Divider />
			<div className="flex flex-wrap items-center gap-2 px-4 py-3 select-none sm:px-5">
				<Button
					size="sm"
					className="rounded-lg"
					disabled={blocked || busy !== null}
					onClick={() => request && onCreate(request)}
					data-testid="automation-draft-create"
				>
					{busy === "create" ? <Spinner size="xs" /> : null}
					Create automation
				</Button>
				<Button
					size="sm"
					variant="ghost"
					className="rounded-lg text-muted-foreground"
					disabled={busy !== null}
					onClick={onDiscard}
					data-testid="automation-draft-discard"
				>
					Discard
				</Button>
				{saving !== "idle" && (
					<span
						className="ml-auto text-xs text-muted-foreground"
						aria-live="polite"
						data-testid="automation-draft-saved"
					>
						{saving === "saving" ? "Saving…" : "Changes saved"}
					</span>
				)}
			</div>
		</>
	);
}
