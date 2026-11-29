import { AppError } from "@/lib/error";

/**
 * What the card does after an edit the server refused, by the refusal's code
 * (soloclef_api/internal/mailconfirm). Nothing is ever saved over a draft
 * that changed underneath the editor without the person being told.
 *
 *   stay    keep the editor and the person's text, and say what is wrong
 *           with it (an address, an empty subject): they fix it and save
 *   rebase  the draft changed while it was being edited (another tab, a
 *           send that failed): show the draft as it is now, keep the
 *           person's text in the editor, and say so; saving again is their
 *           choice, made knowing
 *   close   the draft can no longer be edited (sent, discarded, replaced by
 *           the chat, run out, gone): close the editor and show what it is
 */
export type EditRefusal = {
	next: "stay" | "rebase" | "close";
	/** Key in the `mail_draft` messages. */
	messageKey: string;
	/** The server's own sentence, for a reason only it can word. */
	detail?: string;
};

export function editRefusal(error: unknown): EditRefusal {
	if (!(error instanceof AppError)) return { next: "stay", messageKey: "edit_failed" };
	if (error.status === 404) return { next: "close", messageKey: "draft_gone" };
	switch (error.code) {
		case "draft_invalid":
			return { next: "stay", messageKey: "edit_invalid", detail: error.message };
		case "draft_edit_conflict":
			return { next: "rebase", messageKey: "edit_conflict" };
		case "draft_replaced":
			return { next: "close", messageKey: "edit_replaced" };
		case "draft_not_pending":
			return { next: "close", messageKey: "edit_not_pending" };
		default:
			return { next: "stay", messageKey: "edit_failed" };
	}
}
