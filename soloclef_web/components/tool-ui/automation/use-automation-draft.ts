"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";
import type { AutomationCreateRequest } from "@/contracts/types/automation.types";
import type { AutomationDraft } from "@/contracts/types/automation-draft.types";
import { automationDraftsApiService } from "@/lib/apis/automation-drafts-api.service";
import { automationsApiService } from "@/lib/apis/automations-api.service";
import { AppError } from "@/lib/error";

/** Whether the card's edits are kept on the draft yet: what the card says under its fields. */
export type SaveState = "idle" | "saving" | "saved";

type State =
	| { phase: "loading" }
	| { phase: "unavailable" }
	| {
			phase: "ready";
			draft: AutomationDraft;
			busy: "create" | "discard" | null;
			/** The server's sentence for the last Create, Discard or save it refused. */
			refusal: string | null;
			saving: SaveState;
			/**
			 * Counts the times the draft changed under the card (another tab, or
			 * the chat replacing it): the card's fields start again from the
			 * draft as it now is, and keep the person's typing otherwise.
			 */
			generation: number;
	  };

/** The server's own sentence for a refusal, or a plain one when it gave none. */
function refusalOf(error: unknown): string {
	if (error instanceof AppError && error.message) return error.message;
	return "That did not go through. Check your connection and try again.";
}

/**
 * One draft card's state: the draft as the server holds it, and the three
 * things the person can do with it.
 *
 * Nothing becomes an automation on its own. The draft is read on mount;
 * create() runs only from a click, refuses while a request is in flight,
 * and sends the person's edited request with the draft's id, so the server
 * creates it at most once (it marks the draft created in the same
 * transaction). A refusal leaves the person's edits on the card with the
 * server's sentence.
 *
 * save() keeps the person's edits on the draft as they make them (the card
 * calls it a moment after they stop typing), each over the version the card
 * showed. That is what lets the chat, asked for a change, start from the
 * person's version rather than its own (soloclef_assistant/automationdrafts,
 * revise.go). A save over a version the draft no longer has is refused by
 * the server, never laid over it: the card shows the draft as it now is and
 * says the change was not kept.
 */
export function useAutomationDraft(draftId: string) {
	const queryClient = useQueryClient();
	const [state, setState] = useState<State>({ phase: "loading" });
	// A ref as well as state: two clicks inside one render would both see the
	// old state, and only one may reach the server.
	const inFlight = useRef(false);
	const saving = useRef(false);

	const load = useCallback(
		async (refusal: string | null, changedUnderneath = false) => {
			try {
				const draft = await automationDraftsApiService.getDraft(draftId);
				setState((previous) => ({
					phase: "ready",
					draft,
					busy: null,
					refusal,
					saving: "idle",
					generation:
						(previous.phase === "ready" ? previous.generation : 0) + (changedUnderneath ? 1 : 0),
				}));
			} catch {
				setState({ phase: "unavailable" });
			}
		},
		[draftId]
	);

	useEffect(() => {
		void load(null);
	}, [load]);

	const act = useCallback(
		async (kind: "create" | "discard", run: () => Promise<unknown>) => {
			if (inFlight.current || state.phase !== "ready") return;
			inFlight.current = true;
			setState({ ...state, busy: kind, refusal: null });
			try {
				await run();
				if (kind === "create") {
					// The Automations list shows it at once, wherever it is open.
					await queryClient.invalidateQueries({ queryKey: ["automations", "list"] });
				}
				await load(null);
			} catch (error) {
				// The draft is read again (another tab may have created it) with
				// the refusal beside it; the card keeps the person's edits.
				await load(refusalOf(error));
			} finally {
				inFlight.current = false;
			}
		},
		[state, load, queryClient]
	);

	const create = useCallback(
		(request: AutomationCreateRequest) =>
			act("create", () =>
				automationsApiService.createAutomation({ ...request, draft_id: draftId })
			),
		[act, draftId]
	);
	const discard = useCallback(
		() => act("discard", () => automationDraftsApiService.discardDraft(draftId)),
		[act, draftId]
	);

	const save = useCallback(
		async (request: AutomationCreateRequest) => {
			if (state.phase !== "ready" || inFlight.current || saving.current) return;
			const version = state.draft.version;
			if (!version) return;
			saving.current = true;
			setState((previous) =>
				previous.phase === "ready" ? { ...previous, saving: "saving" } : previous
			);
			try {
				const saved = await automationDraftsApiService.saveDraft(draftId, version, request);
				setState((previous) =>
					previous.phase === "ready"
						? { ...previous, draft: saved, saving: "saved", refusal: null }
						: previous
				);
			} catch (error) {
				const code = error instanceof AppError ? error.code : undefined;
				if (code === "draft_edit_conflict" || code === "draft_not_pending") {
					// Changed underneath (the chat replaced it, or another tab saved):
					// shown as it now is, and the person told their change was not kept.
					await load(refusalOf(error), true);
				} else {
					// Something Create would refuse too, or no connection: the edits
					// stay on the card with the reason, and the next change tries again.
					setState((previous) =>
						previous.phase === "ready"
							? { ...previous, saving: "idle", refusal: refusalOf(error) }
							: previous
					);
				}
			} finally {
				saving.current = false;
			}
		},
		[state, draftId, load]
	);

	return { state, create, discard, save };
}
