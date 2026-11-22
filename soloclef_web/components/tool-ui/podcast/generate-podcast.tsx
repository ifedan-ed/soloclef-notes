"use client";

import type { ToolCallMessagePartProps } from "@assistant-ui/react";
import { useQueryClient } from "@tanstack/react-query";
import { Loader2, RotateCcw, Undo2, X } from "lucide-react";
import { type ReactNode, useState } from "react";
import { toast } from "sonner";
import { TextShimmerLoader } from "@/components/prompt-kit/loader";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import { Button, buttonVariants } from "@/components/ui/button";
import type { PodcastDetail } from "@/contracts/types/podcast.types";
import { type LivePodcast, storePodcastDetail, usePodcastLive } from "@/hooks/use-podcast-live";
import { podcastsApiService } from "@/lib/apis/podcasts-api.service";
import { BRAND } from "@/lib/brand";
import { BriefReview } from "./brief-review";
import { PodcastErrorState, PodcastPlayer } from "./player";
import type { GeneratePodcastArgs, GeneratePodcastResult } from "./schema";

function WorkingState({
	title,
	label,
	action,
}: {
	title: string;
	label: string;
	action?: ReactNode;
}) {
	return (
		<div className="my-4 max-w-lg overflow-hidden rounded-2xl border bg-muted/30 select-none">
			<div className="flex items-start justify-between gap-3 px-5 pt-5 pb-4">
				<div className="min-w-0">
					<p className="text-sm font-semibold text-foreground line-clamp-2">{title}</p>
					<TextShimmerLoader text={label} size="sm" />
				</div>
				{action}
			</div>
		</div>
	);
}

function NoticeState({ title, message }: { title: string; message: string }) {
	return (
		<div className="my-4 max-w-lg overflow-hidden rounded-2xl border bg-muted/30 select-none">
			<div className="px-5 pt-5 pb-4">
				<p className="text-sm font-semibold text-muted-foreground">{title}</p>
				<p className="text-xs text-muted-foreground mt-0.5">{message}</p>
			</div>
		</div>
	);
}

/**
 * Regenerating reopens the brief and ultimately replaces the current audio,
 * so a stray click is guarded by an inline confirm step.
 */
function RegenerateButton({ podcast }: { podcast: LivePodcast }) {
	const queryClient = useQueryClient();
	const [confirming, setConfirming] = useState(false);
	const [isSubmitting, setIsSubmitting] = useState(false);

	const regenerate = async () => {
		setIsSubmitting(true);
		try {
			storePodcastDetail(queryClient, await podcastsApiService.regenerate(podcast.id));
		} catch (error) {
			toast.error(error instanceof Error ? error.message : "Failed to regenerate the podcast");
		} finally {
			setIsSubmitting(false);
			setConfirming(false);
		}
	};

	if (!confirming) {
		return (
			<Button
				type="button"
				variant="ghost"
				size="sm"
				className="text-muted-foreground"
				onClick={() => setConfirming(true)}
			>
				<RotateCcw className="size-3.5" /> Regenerate
			</Button>
		);
	}

	return (
		<div className="flex items-center gap-2">
			<span className="text-xs text-muted-foreground">
				Reopen the brief and replace this episode?
			</span>
			<Button
				type="button"
				variant="ghost"
				size="sm"
				onClick={() => setConfirming(false)}
				disabled={isSubmitting}
			>
				Keep it
			</Button>
			<Button
				type="button"
				variant="destructive"
				size="sm"
				onClick={regenerate}
				disabled={isSubmitting}
			>
				{isSubmitting ? <Loader2 className="size-3.5 animate-spin" /> : null}
				Regenerate
			</Button>
		</div>
	);
}

/**
 * The way out of an in-flight generation depends on what already exists:
 * a regeneration is reverted (the stored episode survives, so no confirm),
 * while a first-time generation is cancelled (destructive, so confirmed via a
 * dialog — the card header is too cramped to host a confirmation row).
 */
function BackOutButton({ podcastId, hasEpisode }: { podcastId: number; hasEpisode: boolean }) {
	const queryClient = useQueryClient();
	const [isSubmitting, setIsSubmitting] = useState(false);

	const run = async (call: (id: number) => Promise<PodcastDetail>, failure: string) => {
		setIsSubmitting(true);
		try {
			storePodcastDetail(queryClient, await call(podcastId));
		} catch (error) {
			toast.error(error instanceof Error ? error.message : failure);
		} finally {
			setIsSubmitting(false);
		}
	};

	if (hasEpisode) {
		return (
			<Button
				type="button"
				variant="ghost"
				size="sm"
				className="shrink-0 text-muted-foreground"
				disabled={isSubmitting}
				onClick={() =>
					run(podcastsApiService.revertRegeneration, "Failed to restore the current episode")
				}
			>
				{isSubmitting ? (
					<Loader2 className="size-3.5 animate-spin" />
				) : (
					<Undo2 className="size-3.5" />
				)}
				Keep current episode
			</Button>
		);
	}

	return (
		<AlertDialog>
			<AlertDialogTrigger asChild>
				<Button
					type="button"
					variant="ghost"
					size="sm"
					className="shrink-0 text-muted-foreground"
					disabled={isSubmitting}
				>
					<X className="size-3.5" /> Cancel
				</Button>
			</AlertDialogTrigger>
			<AlertDialogContent>
				<AlertDialogHeader>
					<AlertDialogTitle>Cancel this podcast?</AlertDialogTitle>
					<AlertDialogDescription>
						Generation stops and the podcast is discarded. This cannot be undone.
					</AlertDialogDescription>
				</AlertDialogHeader>
				<AlertDialogFooter>
					<AlertDialogCancel>Keep going</AlertDialogCancel>
					<AlertDialogAction
						className={buttonVariants({ variant: "destructive" })}
						onClick={() => run(podcastsApiService.cancel, "Failed to cancel the podcast")}
					>
						Cancel podcast
					</AlertDialogAction>
				</AlertDialogFooter>
			</AlertDialogContent>
		</AlertDialog>
	);
}

/** Status-driven card for an authenticated viewer, kept current by the change stream. */
function LivePodcastCard({
	podcastId,
	fallbackTitle,
}: {
	podcastId: number;
	fallbackTitle: string;
}) {
	const { podcast, isLoading } = usePodcastLive(podcastId);

	if (!podcast) {
		if (isLoading) {
			return <WorkingState title={fallbackTitle} label="Loading podcast" />;
		}
		return (
			<NoticeState
				title="Podcast unavailable"
				message="This podcast no longer exists or you don't have access to it."
			/>
		);
	}

	const title = podcast.title || fallbackTitle;
	// A finished episode is exactly a stamped Artifact; it decides
	// revert-vs-cancel and feeds the player, both straight from the podcast read.
	const artifactId = podcast.artifactId ?? undefined;
	const backOut = <BackOutButton podcastId={podcast.id} hasEpisode={artifactId != null} />;

	switch (podcast.status) {
		case "pending":
			return <WorkingState title={title} label="Preparing brief" />;
		case "drafting":
			return <WorkingState title={title} label="Drafting transcript" action={backOut} />;
		case "rendering":
			return <WorkingState title={title} label="Rendering audio" action={backOut} />;
		case "awaiting_brief":
			// The gate lives right in the chat: the form is the card, so there
			// is nothing to open and nothing to dismiss.
			if (!podcast.spec) {
				return <WorkingState title={title} label="Preparing brief" />;
			}
			return (
				<div className="my-4 max-w-xl overflow-hidden rounded-2xl border bg-muted/30">
					<div className="flex items-start justify-between gap-3 px-5 pt-5 pb-3 select-none">
						<div className="min-w-0">
							<p className="text-sm font-semibold text-foreground line-clamp-2">{title}</p>
							<p className="text-xs text-muted-foreground mt-0.5">
								Confirm the language, voices, and length — the episode generates automatically after
								you approve.
							</p>
						</div>
						{backOut}
					</div>
					<div className="mx-5 h-px bg-border/50" />
					<div className="px-5 py-4">
						<BriefReview podcast={podcast} spec={podcast.spec} />
					</div>
				</div>
			);
		case "awaiting_review":
			// Legacy rows parked at the removed transcript gate; the only way
			// forward is regenerating through the brief gate.
			return (
				<div className="my-4 max-w-lg overflow-hidden rounded-2xl border bg-muted/30 select-none">
					<div className="px-5 pt-5 pb-4">
						<p className="text-sm font-semibold text-foreground line-clamp-2">{title}</p>
						<p className="text-xs text-muted-foreground mt-0.5">
							This podcast was drafted before audio rendering became automatic.
						</p>
					</div>
					<div className="mx-5 h-px bg-border/50" />
					<div className="flex justify-end px-5 py-3">
						<RegenerateButton podcast={podcast} />
					</div>
				</div>
			);
		case "ready":
			return (
				<div>
					<PodcastPlayer
						podcastId={podcast.id}
						artifactId={artifactId}
						title={title}
						durationMs={podcast.durationSeconds ? podcast.durationSeconds * 1000 : undefined}
					/>
					<div className="-mt-2 mb-4 flex max-w-lg justify-end">
						<RegenerateButton podcast={podcast} />
					</div>
				</div>
			);
		case "failed":
			return <PodcastErrorState title={title} error={podcast.error || "Generation failed"} />;
		case "cancelled":
			return <NoticeState title="Podcast cancelled" message="This podcast was cancelled." />;
	}
}

/**
 * Tool UI for `generate_podcast`. The tool only prepares the podcast (it
 * returns with the brief awaiting review), so this card follows the lifecycle
 * through the change stream, rendering the brief form inline at the gate. It
 * only ever runs in the owner's own chat: a chat has no public page.
 */
export const GeneratePodcastToolUI = ({
	args,
	result,
	status,
}: ToolCallMessagePartProps<GeneratePodcastArgs, GeneratePodcastResult>) => {
	const title = args.podcast_title || `${BRAND.name} Podcast`;

	if (status.type === "running" || status.type === "requires-action") {
		return <WorkingState title={title} label="Preparing podcast" />;
	}

	if (status.type === "incomplete") {
		if (status.reason === "cancelled") {
			return <NoticeState title="Podcast cancelled" message="Podcast preparation was cancelled." />;
		}
		if (status.reason === "error") {
			return (
				<PodcastErrorState
					title={title}
					error={typeof status.error === "string" ? status.error : "An error occurred"}
				/>
			);
		}
	}

	if (!result) {
		return <WorkingState title={title} label="Preparing podcast" />;
	}

	if (result.podcast_id) {
		return <LivePodcastCard podcastId={result.podcast_id} fallbackTitle={result.title || title} />;
	}

	if (result.status === "failed" || result.status === "error") {
		return <PodcastErrorState title={title} error={result.error || "Generation failed"} />;
	}

	// A result with no podcast id (some saved chats hold one that names only a
	// background job) has nothing the lifecycle API can look up.
	return (
		<NoticeState
			title="Podcast unavailable"
			message="This podcast was generated with an older version. Please generate a new one."
		/>
	);
};
