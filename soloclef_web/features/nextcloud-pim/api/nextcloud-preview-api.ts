import { baseApiService } from "@/lib/apis/base-api.service";
import { type PreviewAnswer, previewAnswerSchema } from "../nextcloud-pim-card";

/**
 * What a waiting change will do, read by the server from the paused turn's
 * own call (never from what the page holds) and worked out from Nextcloud
 * as it is now: GET /api/v1/threads/{id}/pending-interrupts/preview.
 */
export function getChangePreview(threadId: number, callId: string): Promise<PreviewAnswer> {
	const query = new URLSearchParams({ call_id: callId });
	return baseApiService.get(
		`/api/v1/threads/${threadId}/pending-interrupts/preview?${query.toString()}`,
		previewAnswerSchema
	);
}
