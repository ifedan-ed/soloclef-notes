"use client";

import { PaperclipIcon, XIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { type FormEvent, useId, useState } from "react";
import { Button } from "@/components/ui/button";
import { Spinner } from "@/components/ui/spinner";
import { Textarea } from "@/components/ui/textarea";
import type { DraftEdit, MailDraft } from "../api/mail-draft-api";
import type { SaveOutcome } from "../hooks/use-mail-draft";
import { fileSize } from "../lib/file-size";
import { keptFiles } from "../lib/kept-files";
import { formatRecipients, parseRecipients } from "../lib/recipient-text";

type Fields = Omit<DraftEdit, "content_hash">;

/**
 * The draft's editable fields: recipients, subject, text, and which files it
 * keeps. The sender and the files themselves are not editable here: a file
 * can be taken off, never put on, so every file is still one the card listed.
 *
 * The form starts from the draft it was opened on and keeps the person's
 * text while the card behind it refreshes (a save refused because the draft
 * changed meanwhile), so nothing they typed is lost to someone else's change.
 * Saving sends nothing; the card shows the saved draft, and Send sends that.
 */
export function DraftEditor({
	draft,
	saving,
	onSave,
	onClose,
}: {
	draft: MailDraft;
	saving: boolean;
	onSave: (fields: Fields) => Promise<SaveOutcome>;
	onClose: () => void;
}) {
	const t = useTranslations("mail_draft");
	const id = useId();
	const [to, setTo] = useState(() => formatRecipients(draft.to));
	const [cc, setCc] = useState(() => formatRecipients(draft.cc));
	const [bcc, setBcc] = useState(() => formatRecipients(draft.bcc));
	const [subject, setSubject] = useState(draft.subject);
	const [body, setBody] = useState(draft.body);
	// The files the person took off (keptFiles says why by key, not position).
	const [removed, setRemoved] = useState<ReadonlySet<string>>(() => new Set());
	const shown = keptFiles(draft.attachments, removed);

	const submit = async (event: FormEvent) => {
		event.preventDefault();
		if (saving) return;
		const outcome = await onSave({
			to: parseRecipients(to),
			cc: parseRecipients(cc),
			bcc: parseRecipients(bcc),
			subject,
			body,
			keep_attachments: shown.map(({ index }) => index),
		});
		if (outcome !== "editing") onClose();
	};

	const field = (name: string) => `${id}-${name}`;
	const recipientRows: { name: string; label: string; value: string; set: (v: string) => void }[] =
		[
			{ name: "to", label: t("to"), value: to, set: setTo },
			{ name: "cc", label: t("cc"), value: cc, set: setCc },
			{ name: "bcc", label: t("bcc"), value: bcc, set: setBcc },
		];

	return (
		<form onSubmit={(event) => void submit(event)} data-testid="mail-draft-editor">
			<div className="space-y-2 px-4 py-3 sm:px-5">
				{/* The sender is not editable, but the editor still says who it is from. */}
				<div className="grid grid-cols-[3.5rem_minmax(0,1fr)] gap-x-3 text-sm">
					<p className="text-xs text-muted-foreground">{t("from")}</p>
					<p className="min-w-0 [overflow-wrap:anywhere]">
						{draft.from.name ? `${draft.from.name} <${draft.from.email}>` : draft.from.email}
					</p>
				</div>
				{recipientRows.map((row) => (
					<div
						key={row.name}
						className="grid grid-cols-[3.5rem_minmax(0,1fr)] items-start gap-x-3 text-sm"
					>
						<label htmlFor={field(row.name)} className="pt-2 text-xs text-muted-foreground">
							{row.label}
						</label>
						{/* A field that grows with its text, not a one-line input: every
						    recipient stays in view, as on the card, never scrolled out of sight. */}
						<Textarea
							id={field(row.name)}
							rows={1}
							value={row.value}
							onChange={(event) => row.set(event.target.value)}
							placeholder={row.name === "to" ? t("recipients_placeholder") : undefined}
							autoComplete="off"
							spellCheck={false}
							disabled={saving}
							className="min-h-8 resize-none bg-background/60 py-1.5 [overflow-wrap:anywhere]"
							data-testid={`mail-draft-edit-${row.name}`}
						/>
					</div>
				))}
			</div>
			<div className="mx-4 h-px bg-border/50 sm:mx-5" />
			<div className="space-y-2 px-4 py-3 sm:px-5">
				<label htmlFor={field("subject")} className="sr-only">
					{t("subject")}
				</label>
				{/* Grows like the recipient fields so a long subject is read whole,
				    but stays one line of text: a subject cannot hold a line break,
				    so Enter saves and a pasted break becomes a space. */}
				<Textarea
					id={field("subject")}
					rows={1}
					value={subject}
					onChange={(event) => setSubject(event.target.value.replace(/\r?\n/g, " "))}
					onKeyDown={(event) => {
						if (event.key === "Enter" && !event.nativeEvent.isComposing) {
							event.preventDefault();
							event.currentTarget.form?.requestSubmit();
						}
					}}
					placeholder={t("subject")}
					disabled={saving}
					className="min-h-8 resize-none bg-background/60 py-1.5 font-medium [overflow-wrap:anywhere]"
					data-testid="mail-draft-edit-subject"
				/>
				<label htmlFor={field("body")} className="sr-only">
					{t("body")}
				</label>
				<Textarea
					id={field("body")}
					value={body}
					onChange={(event) => setBody(event.target.value)}
					disabled={saving}
					className="max-h-[60vh] min-h-48 bg-background/60 leading-relaxed"
					data-testid="mail-draft-edit-body"
				/>
				{shown.length > 0 && (
					<ul className="space-y-1.5">
						{shown.map(({ file, index, key }) => {
							const size = fileSize(file.size);
							return (
								<li
									key={`${index}:${key}`}
									className="flex min-w-0 items-center gap-2 rounded-md border border-border/50 bg-background/60 py-1 pr-1 pl-2.5"
								>
									<PaperclipIcon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden />
									<p className="min-w-0 flex-1 text-sm [overflow-wrap:anywhere]">
										{file.name}{" "}
										<span className="whitespace-nowrap text-xs text-muted-foreground">
											{t(size.key, { size: size.value })}
										</span>
									</p>
									<Button
										type="button"
										variant="ghost"
										size="icon"
										className="size-7 shrink-0 text-muted-foreground"
										onClick={() => setRemoved((now) => new Set(now).add(key))}
										disabled={saving}
										aria-label={t("remove_attachment", { name: file.name })}
										data-testid="mail-draft-edit-remove-file"
									>
										<XIcon className="size-3.5" aria-hidden />
									</Button>
								</li>
							);
						})}
					</ul>
				)}
			</div>
			<div className="mx-4 h-px bg-border/50 sm:mx-5" />
			<div className="flex flex-wrap items-center gap-2 px-4 py-3 select-none sm:px-5">
				<Button
					type="submit"
					size="sm"
					className="relative rounded-lg"
					disabled={saving}
					data-testid="mail-draft-edit-save"
				>
					<span className={saving ? "opacity-0" : ""}>{t("save")}</span>
					{saving && <Spinner size="xs" className="absolute" />}
				</Button>
				<Button
					type="button"
					variant="ghost"
					size="sm"
					className="rounded-lg text-muted-foreground"
					onClick={onClose}
					disabled={saving}
					data-testid="mail-draft-edit-cancel"
				>
					{t("cancel")}
				</Button>
			</div>
		</form>
	);
}
