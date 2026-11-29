import type { MailDraft } from "../api/mail-draft-api";

type DraftFile = MailDraft["attachments"][number];

/** One file as the card tells it apart from the others. */
export function fileKey(file: DraftFile): string {
	return `${file.name}\u0000${file.size}\u0000${file.type}\u0000${file.origin}`;
}

/**
 * The draft's files the editor keeps, with their positions in the draft as
 * it is now: the positions an edit names (keep_attachments). The person's
 * removals are held by what the card shows of each file, not by position,
 * because a refused save shows a newer draft whose list may be shorter, and a
 * removal must still mean the file the person removed. Two identical entries
 * are taken off together.
 */
export function keptFiles(attachments: DraftFile[], removed: ReadonlySet<string>) {
	return attachments
		.map((file, index) => ({ file, index, key: fileKey(file) }))
		.filter(({ key }) => !removed.has(key));
}
