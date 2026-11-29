import type { AutomationCreateRequest } from "@/contracts/types/automation.types";
import { automationDraft } from "@/contracts/types/automation-draft.types";
import { baseApiService } from "./base-api.service";

const BASE = "/api/v1/automation-drafts";

/**
 * A chat draft's three routes: read it, keep the person's edit of it, and
 * discard it. Creating one is the
 * ordinary create route with the draft's id (automationsApiService), so the
 * server has one place that saves an automation.
 */
class AutomationDraftsApiService {
	getDraft = async (draftId: string) =>
		baseApiService.get(`${BASE}/${encodeURIComponent(draftId)}`, automationDraft);

	/** Keeps the card's edit on the draft, made over the version the card showed. */
	saveDraft = async (draftId: string, version: string, request: AutomationCreateRequest) =>
		baseApiService.put(`${BASE}/${encodeURIComponent(draftId)}`, automationDraft, {
			body: { version, request },
		});

	discardDraft = async (draftId: string) =>
		baseApiService.post(`${BASE}/${encodeURIComponent(draftId)}/discard`, automationDraft);
}

export const automationDraftsApiService = new AutomationDraftsApiService();
