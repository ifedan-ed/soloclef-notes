import { ADD_SOURCES_TOOL, parseAddSourcesCard } from "@/features/add-sources/add-sources-card";
import { DRAW_FIGURE_TOOL, parseFigureCard } from "@/features/figures/figure-card";
import {
	DRAFT_EMAIL_TOOL,
	parseDraftCardPayload,
} from "@/features/mail-draft-confirm/lib/draft-card-payload";
import {
	NEXTCLOUD_PIM_TOOLS,
	parseNextcloudCard,
} from "@/features/nextcloud-pim/nextcloud-pim-card";
import { parsePageReaderCard, readsPages } from "@/features/page-reader/page-reader-card";
import {
	type ActivityData,
	type ActivityJournal,
	type ActivityTimingData,
	extractActivityJournal,
} from "@/lib/chat/activity-journal";

export interface TracePartLike {
	type?: unknown;
	data?: unknown;
	text?: unknown;
	code?: unknown;
	toolName?: unknown;
	toolCallId?: unknown;
	result?: unknown;
	metadata?: unknown;
}

export type TurnHeaderPhase = "spellweaving" | "responded";

export const LIVE_TURN_SEGMENT_KEY = "live-turn-segment";

export type TurnRenderItem =
	| {
			kind: "segment";
			key: string;
			segmentId: string | null;
			indices: readonly number[];
			phase: TurnHeaderPhase | null;
			live: boolean;
	  }
	| {
			kind: "text" | "body-tool";
			key: string;
			index: number;
	  };

/**
 * Build the canonical activity lookup. Duplicate snapshots are resolved by ID;
 * a terminal snapshot never regresses to a later non-terminal snapshot.
 */
export function buildActivityLookup(parts: readonly TracePartLike[]): ActivityJournal {
	return extractActivityJournal(parts);
}

export function getToolActivityId(part: TracePartLike): string | null {
	if (part.type !== "tool-call" || typeof part.metadata !== "object" || part.metadata === null) {
		return null;
	}
	const activityId = (part.metadata as Record<string, unknown>).activityId;
	return typeof activityId === "string" && activityId.length > 0 ? activityId : null;
}

export function isBodyTool(part: TracePartLike, bodyToolNames: ReadonlySet<string>): boolean {
	if (
		part.type !== "tool-call" ||
		typeof part.toolName !== "string" ||
		!bodyToolNames.has(part.toolName)
	) {
		return false;
	}
	// The page reader has a card only for a finished call that read back as
	// one. Waiting for approval, running, or failed as a whole, it is a step
	// in the trace like any other process tool.
	if (readsPages(part.toolName)) return parsePageReaderCard(part.result) !== null;
	// A drafted email has its card once the call has ended with a draft;
	// while it runs, or when it failed, it is a step like any other.
	if (part.toolName === DRAFT_EMAIL_TOOL) return parseDraftCardPayload(part.result) !== null;
	// A figure is drawn in the answer once it has one. While it is being
	// drawn, or when the server refused it (the model then corrects and calls
	// again, or answers in words), it is a step like any other.
	if (part.toolName === DRAW_FIGURE_TOOL) return parseFigureCard(part.result) !== null;
	// Sources added have their card once the call has ended with its list;
	// waiting for approval or running, it is a step like any other.
	if (part.toolName === ADD_SOURCES_TOOL) return parseAddSourcesCard(part.result) !== null;
	// A Nextcloud contact, event or note has its card once the call ended
	// with one; waiting for approval, running or failed, it is a step.
	if (NEXTCLOUD_PIM_TOOLS.includes(part.toolName)) return parseNextcloudCard(part.result) !== null;
	if (part.toolName !== "save_artifact") return true;
	if (typeof part.result !== "object" || part.result === null) return false;
	const result = part.result as Record<string, unknown>;
	return (
		result.status === "saved" &&
		typeof result.artifact_id === "number" &&
		Number.isFinite(result.artifact_id)
	);
}

function getNoTraceTurnHeaderPhase({
	parts,
	bodyToolNames,
	threadRunning,
	timingStatus,
}: {
	parts: readonly TracePartLike[];
	bodyToolNames: ReadonlySet<string>;
	threadRunning: boolean;
	timingStatus?: ActivityTimingData["status"];
}): TurnHeaderPhase | null {
	if (threadRunning) return "spellweaving";
	if (timingStatus !== "completed") return null;

	const failed = parts.some(
		(part) =>
			part.type === "status" &&
			(part.code === "error" || part.code === "cancelled" || part.code === "no_response")
	);
	if (failed) return null;

	const hasVisibleOutput = parts.some(
		(part) =>
			(part.type === "text" && typeof part.text === "string" && part.text.trim().length > 0) ||
			isBodyTool(part, bodyToolNames)
	);
	return hasVisibleOutput ? "responded" : null;
}

function traceSegmentId(parts: readonly TracePartLike[], firstIndex: number): string {
	const firstPart = parts[firstIndex];
	if (firstPart?.type === "tool-call" && typeof firstPart.toolCallId === "string") {
		return `trace:${firstPart.toolCallId}`;
	}
	return `trace:${firstIndex}`;
}

function partKey(part: TracePartLike, index: number): string {
	return part.type === "tool-call" && typeof part.toolCallId === "string"
		? `part:${part.toolCallId}`
		: `part:${index}`;
}

/**
 * Projects canonical wire parts into the single sibling list rendered by a turn.
 * The final trace (or the no-trace placeholder) owns one message-scoped live key,
 * allowing React to move that slot without remounting it.
 */
export function buildTurnRenderItems({
	parts,
	bodyToolNames,
	showReasoning,
	threadRunning,
	timingStatus,
}: {
	parts: readonly TracePartLike[];
	bodyToolNames: ReadonlySet<string>;
	showReasoning: boolean;
	threadRunning: boolean;
	timingStatus?: ActivityTimingData["status"];
}): readonly TurnRenderItem[] {
	const items: TurnRenderItem[] = [];
	let traceIndices: number[] = [];

	const flushTrace = () => {
		if (traceIndices.length === 0) return;
		const segmentId = traceSegmentId(parts, traceIndices[0]);
		items.push({
			kind: "segment",
			key: segmentId,
			segmentId,
			indices: traceIndices,
			phase: null,
			live: false,
		});
		traceIndices = [];
	};

	for (let index = 0; index < parts.length; index += 1) {
		const part = parts[index];
		const isTrace =
			(part.type === "reasoning" && showReasoning) ||
			(part.type === "tool-call" && !isBodyTool(part, bodyToolNames));
		if (isTrace) {
			traceIndices.push(index);
			continue;
		}

		flushTrace();
		if (part.type === "text") {
			items.push({ kind: "text", key: partKey(part, index), index });
		} else if (isBodyTool(part, bodyToolNames)) {
			items.push({ kind: "body-tool", key: partKey(part, index), index });
		}
	}
	flushTrace();

	const lastTraceItemIndex = items.findLastIndex((item) => item.kind === "segment");
	if (lastTraceItemIndex >= 0) {
		const lastTrace = items[lastTraceItemIndex];
		if (lastTrace.kind === "segment") {
			items[lastTraceItemIndex] = {
				...lastTrace,
				key: LIVE_TURN_SEGMENT_KEY,
				live: true,
			};
		}
		return items;
	}

	const phase = getNoTraceTurnHeaderPhase({
		parts,
		bodyToolNames,
		threadRunning,
		timingStatus,
	});
	if (phase) {
		items.unshift({
			kind: "segment",
			key: LIVE_TURN_SEGMENT_KEY,
			segmentId: null,
			indices: [],
			phase,
			live: true,
		});
	}
	return items;
}

/** First wire position for each canonical activity, used to suppress duplicate tool relays. */
export function firstToolIndexByActivityId(
	parts: readonly TracePartLike[]
): ReadonlyMap<string, number> {
	const result = new Map<string, number>();
	for (let index = 0; index < parts.length; index += 1) {
		const activityId = getToolActivityId(parts[index]);
		if (activityId && !result.has(activityId)) result.set(activityId, index);
	}
	return result;
}

export function getTraceLeafKind({
	part,
	index,
	activities,
	firstActivityIndices,
	showReasoning,
}: {
	part: TracePartLike;
	index: number;
	activities: ReadonlyMap<string, ActivityData>;
	firstActivityIndices: ReadonlyMap<string, number>;
	showReasoning: boolean;
}): "reasoning" | "activity" | null {
	if (part.type === "reasoning") {
		return showReasoning && typeof part.text === "string" && part.text.length > 0
			? "reasoning"
			: null;
	}
	if (part.type !== "tool-call") return null;
	const activityId = getToolActivityId(part);
	return activityId && activities.has(activityId) && firstActivityIndices.get(activityId) === index
		? "activity"
		: null;
}

export function hasExpandableTraceDetails({
	parts,
	indices,
	activities,
	firstActivityIndices,
	showReasoning,
}: {
	parts: readonly TracePartLike[];
	indices: readonly number[];
	activities: ReadonlyMap<string, ActivityData>;
	firstActivityIndices: ReadonlyMap<string, number>;
	showReasoning: boolean;
}): boolean {
	for (const index of indices) {
		const kind = getTraceLeafKind({
			part: parts[index],
			index,
			activities,
			firstActivityIndices,
			showReasoning,
		});
		if (kind !== null) return true;
	}
	return false;
}
