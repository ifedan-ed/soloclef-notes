import { atom } from "jotai";

/** A message that never reached the server: its text. */
export interface FailedSendDraft {
	text: string;
}

/** Set by the chat engine when a send fails before the server accepts it. */
export const failedSendDraftAtom = atom<FailedSendDraft | null>(null);

/**
 * What to put back in the composer after a failed send. The text returns only
 * to an empty composer, so nothing typed since is overwritten.
 */
export function draftToRestore(
	composer: { isEmpty: boolean },
	failed: FailedSendDraft
): { text: string | null } {
	return { text: composer.isEmpty && failed.text.trim() ? failed.text : null };
}
