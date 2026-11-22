"use client";

import { useTranslations } from "next-intl";
import { type FC, type FormEvent, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { AppError } from "@/lib/error";
import type { EmailImapAccount, NewEmailImapAccount } from "../api/email-imap-api";
import type { JmapAccount, NewJmapAccount } from "../api/jmap-mail-api";
import { normalizedServerUrl } from "../lib/mailboxes";

/** The kinds a person picks between. Microsoft is a sign-in, not a form. */
export type AddKind = "jmap" | "imap" | "microsoft";

/** What the form starts with: a refused mailbox opens it filled in. */
export interface AddMailboxPreset {
	kind: AddKind;
	address?: string;
	server?: string;
	port?: number;
	label?: string;
}

interface AddMailboxFormProps {
	preset?: AddMailboxPreset;
	/** Whether this server can connect Microsoft mailboxes; undefined while asking. */
	microsoftConfigured: boolean | undefined;
	onAddJmap: (account: NewJmapAccount) => Promise<JmapAccount>;
	onAddImap: (account: NewEmailImapAccount) => Promise<EmailImapAccount>;
	onConnectMicrosoft: () => Promise<void>;
	connectingMicrosoft: boolean;
	onAdded: () => void;
	/** Absent when there is nothing to go back to (no mailbox yet). */
	onCancel?: () => void;
}

/**
 * Add a mailbox: the person picks how it connects first (JMAP, IMAP, or
 * Microsoft's sign-in where the server offers it), then fills only what
 * that kind needs. Add signs in before anything is saved, so the server's
 * refusal is shown here, under the form, in its own words.
 */
export const AddMailboxForm: FC<AddMailboxFormProps> = ({
	preset,
	microsoftConfigured,
	onAddJmap,
	onAddImap,
	onConnectMicrosoft,
	connectingMicrosoft,
	onAdded,
	onCancel,
}) => {
	const t = useTranslations("mail_connect");
	const [kind, setKind] = useState<AddKind>(preset?.kind ?? "jmap");
	const [form, setForm] = useState({
		address: preset?.address ?? "",
		server: preset?.server ?? "",
		port: String(preset?.port ?? 993),
		tls: true,
		password: "",
		label: preset?.label ?? "",
	});
	const [problem, setProblem] = useState<string | null>(null);
	const [saving, setSaving] = useState(false);

	const set = <K extends keyof typeof form>(key: K, value: (typeof form)[K]) => {
		setForm((now) => ({ ...now, [key]: value }));
		setProblem(null);
	};

	const serverUrl = normalizedServerUrl(form.server);
	const jmapServerInvalid = kind === "jmap" && form.server.trim() !== "" && serverUrl === null;
	const port = Number.parseInt(form.port, 10);
	const portValid = Number.isInteger(port) && port >= 1 && port <= 65535;
	const filled =
		form.address.trim() !== "" &&
		form.password !== "" &&
		(kind === "jmap" ? serverUrl !== null : form.server.trim() !== "" && portValid);

	const submit = async (event: FormEvent) => {
		event.preventDefault();
		if (!filled || saving) return;
		setSaving(true);
		setProblem(null);
		try {
			const label = form.label.trim() || undefined;
			const created =
				kind === "jmap"
					? await onAddJmap({
							label,
							server_url: serverUrl as string,
							username: form.address.trim(),
							// Not trimmed: an app password is used exactly as the server showed it.
							app_password: form.password,
						})
					: await onAddImap({
							label: label ?? form.address.trim(),
							host: form.server.trim(),
							port,
							use_tls: form.tls,
							username: form.address.trim(),
							app_password: form.password,
						});
			toast.success(t("added", { label: created.label }));
			onAdded();
		} catch (error) {
			// A refusal (400/422) is the server's sentence about this mailbox;
			// anything else is a fault with nothing useful to show.
			const status = error instanceof AppError ? error.status : undefined;
			setProblem(
				(status === 400 || status === 422) && error instanceof Error && error.message
					? error.message
					: t("add_failed")
			);
		} finally {
			setSaving(false);
		}
	};

	const kinds = [
		{ value: "jmap", label: "JMAP" },
		{ value: "imap", label: "IMAP" },
		...(microsoftConfigured ? [{ value: "microsoft", label: "Microsoft" }] : []),
	];

	return (
		<form className="flex flex-col gap-4" onSubmit={submit} data-testid="add-mailbox-form">
			<SegmentedControl
				value={kind}
				options={kinds}
				onValueChange={(value) => {
					setKind(value as AddKind);
					setProblem(null);
				}}
				ariaLabel={t("kind")}
			/>

			{kind === "microsoft" ? (
				<div className="flex flex-col gap-3">
					<Button
						type="button"
						className="relative w-full sm:w-fit"
						onClick={() => void onConnectMicrosoft()}
						disabled={connectingMicrosoft}
						data-testid="connect-microsoft"
					>
						<span className={connectingMicrosoft ? "opacity-0" : ""}>{t("microsoft_sign_in")}</span>
						{connectingMicrosoft && <Spinner size="xs" className="absolute" />}
					</Button>
				</div>
			) : (
				<>
					<div className="grid grid-cols-6 gap-3">
						<Field id="mail-address" label={t("address")} className="col-span-6">
							<Input
								id="mail-address"
								type="email"
								autoComplete="username"
								placeholder="you@example.org"
								value={form.address}
								onChange={(e) => set("address", e.target.value)}
							/>
						</Field>
						{kind === "jmap" ? (
							<Field id="mail-server" label={t("jmap_server")} className="col-span-6">
								<Input
									id="mail-server"
									inputMode="url"
									autoComplete="url"
									placeholder="https://mail.example.org"
									value={form.server}
									aria-invalid={jmapServerInvalid}
									onChange={(e) => set("server", e.target.value)}
								/>
								{jmapServerInvalid && (
									<p className="text-xs text-destructive">{t("server_invalid")}</p>
								)}
							</Field>
						) : (
							<>
								<Field id="mail-server" label={t("imap_server")} className="col-span-4">
									<Input
										id="mail-server"
										placeholder="imap.example.org"
										value={form.server}
										onChange={(e) => set("server", e.target.value)}
									/>
								</Field>
								<Field id="mail-port" label={t("port")} className="col-span-2">
									<Input
										id="mail-port"
										type="number"
										inputMode="numeric"
										min={1}
										max={65535}
										value={form.port}
										aria-invalid={!portValid}
										onChange={(e) => set("port", e.target.value)}
									/>
								</Field>
							</>
						)}
						<Field id="mail-password" label={t("app_password")} className="col-span-6">
							<Input
								id="mail-password"
								type="password"
								autoComplete="new-password"
								value={form.password}
								onChange={(e) => set("password", e.target.value)}
							/>
						</Field>
						<Field id="mail-label" label={t("name")} className="col-span-6">
							<Input
								id="mail-label"
								placeholder={t("name_placeholder")}
								value={form.label}
								onChange={(e) => set("label", e.target.value)}
							/>
						</Field>
						{kind === "imap" && (
							<div className="col-span-6 flex items-center justify-between gap-3">
								<Label htmlFor="mail-tls">{t("tls")}</Label>
								<Switch
									id="mail-tls"
									checked={form.tls}
									onCheckedChange={(checked) => set("tls", checked)}
								/>
							</div>
						)}
					</div>

					{problem && (
						<p
							role="alert"
							className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive"
						>
							{problem}
						</p>
					)}

					<div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
						{onCancel && (
							<Button type="button" variant="ghost" onClick={onCancel} disabled={saving}>
								{t("cancel")}
							</Button>
						)}
						<Button type="submit" className="relative" disabled={!filled || saving}>
							<span className={saving ? "opacity-0" : ""}>{t("add")}</span>
							{saving && <Spinner size="xs" className="absolute" />}
						</Button>
					</div>
				</>
			)}
		</form>
	);
};

/** A label over its control, with room for a line under it. */
function Field({
	id,
	label,
	className,
	children,
}: {
	id: string;
	label: string;
	className?: string;
	children: React.ReactNode;
}) {
	return (
		<div className={`flex flex-col gap-1.5 ${className ?? ""}`}>
			<Label htmlFor={id}>{label}</Label>
			{children}
		</div>
	);
}
