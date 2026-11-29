"use client";

import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { ConnectorCard } from "@/components/assistant-ui/connector-popup/components/connector-card";
import { Button } from "@/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
} from "@/components/ui/dialog";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { Spinner } from "@/components/ui/spinner";
import { replaceAddressQuery } from "@/lib/routing/replace-query";
import {
	connectionOf,
	type KeyChoice,
	keyChoiceOf,
	keyStatusOf,
} from "../api/web-search-connect-api";
import { useWebSearchConnections } from "../hooks/use-web-search-connections";
import {
	CONNECT_PARAM,
	providerToConnect,
	WEB_SEARCH_PROVIDER_INFO,
	type WebSearchProvider,
} from "../model/web-search-providers";
import { WebSearchKeyForm } from "./web-search-key-form";

/**
 * Exa, Tavily or Browserbase on the Connectors page. The card says whose
 * key is used: the server's, the person's own (masked), or none. Manage
 * opens a dialog to pick which key is used (offered only when the server
 * has one) and to add, replace or remove the person's own key. The server's
 * key is never shown. `?connect=<provider>` (from the research box) opens
 * the dialog.
 */
export function WebSearchConnectorCard({ provider }: { provider: WebSearchProvider }) {
	const t = useTranslations("web_search_connect");
	const info = WEB_SEARCH_PROVIDER_INFO[provider];
	const { connections, connect, disconnect, choose } = useWebSearchConnections();
	const connection = connectionOf(connections, provider);
	const [open, setOpen] = useState(false);
	const [picked, setPicked] = useState<KeyChoice>("own");
	const [replacing, setReplacing] = useState(false);
	const [confirming, setConfirming] = useState(false);
	const [error, setError] = useState<string | null>(null);

	const params = useSearchParams();
	const asked = providerToConnect(new URLSearchParams(params.toString())) === provider;
	useEffect(() => {
		if (!asked || !connection) return;
		setPicked(keyChoiceOf(connection));
		setOpen(true);
		// Said once: a reload or a back-navigation does not reopen it.
		const next = new URLSearchParams(params.toString());
		next.delete(CONNECT_PARAM);
		replaceAddressQuery(next.toString());
	}, [asked, params, connection]);

	// The list not yet in: no card rather than a card that changes its mind.
	if (!connection) return null;

	const status = keyStatusOf(connection);
	const own = connection.own_key;
	const openDialog = () => {
		setPicked(keyChoiceOf(connection));
		setReplacing(false);
		setConfirming(false);
		setError(null);
		setOpen(true);
	};

	const saveKey = (apiKey: string, projectId?: string) => {
		setError(null);
		connect.mutate(
			{ provider, apiKey, projectId },
			{
				onSuccess: () => {
					toast.success(t("saved_toast", { provider: info.title }));
					setReplacing(false);
					setPicked("own");
					setOpen(false);
				},
				onError: (cause) =>
					setError(cause instanceof Error && cause.message ? cause.message : t("save_failed")),
			}
		);
	};

	const removeKey = () => {
		disconnect.mutate(provider, {
			onSuccess: () => {
				toast.success(t("removed_toast", { provider: info.title }));
				setConfirming(false);
				setOpen(false);
			},
			onError: () => toast.error(t("remove_failed", { provider: info.title })),
		});
	};

	// Picking a key that is there is stored at once; picking "My own key"
	// before one is added only shows the form, and adding it chooses it.
	const pick = (value: string) => {
		const next = value as KeyChoice;
		const before = picked;
		setPicked(next);
		setReplacing(false);
		setConfirming(false);
		setError(null);
		if ((next === "own" && !own) || next === connection.uses) return;
		choose.mutate(
			{ provider, uses: next },
			{
				onError: () => {
					setPicked(before);
					toast.error(t("choose_failed"));
				},
			}
		);
	};

	const showOwn = !connection.server_key || picked === "own";
	const showForm = !own || replacing;

	return (
		<>
			<ConnectorCard
				testId={`web-search-card-${provider}`}
				title={info.title}
				connectorType={info.connectorType}
				status={
					status.kind === "server"
						? t("status_server")
						: status.kind === "own"
							? t("status_own", { mask: status.mask })
							: t("status_none")
				}
				tone={status.kind === "none" ? "muted" : "connected"}
				actionLabel={t("manage")}
				actionVariant={status.kind === "none" ? "default" : "outline"}
				onAction={openDialog}
			/>
			<Dialog open={open} onOpenChange={setOpen}>
				<DialogContent
					className="w-[calc(100%-1.5rem)] grid-cols-[minmax(0,1fr)] gap-5 sm:max-w-md"
					data-testid={`web-search-dialog-${provider}`}
				>
					<DialogHeader className="pr-8 text-left">
						<DialogTitle>{info.title}</DialogTitle>
						<DialogDescription className="sr-only">
							{t("dialog_description", { provider: info.title })}
						</DialogDescription>
					</DialogHeader>
					{connection.server_key && (
						<SegmentedControl
							value={picked}
							options={[
								{ value: "server", label: t("uses_server"), disabled: choose.isPending },
								{ value: "own", label: t("uses_own"), disabled: choose.isPending },
							]}
							onValueChange={pick}
							ariaLabel={t("uses_label")}
						/>
					)}
					{showOwn &&
						(showForm ? (
							<WebSearchKeyForm
								provider={provider}
								saving={connect.isPending}
								error={error}
								autoFocus
								onSubmit={saveKey}
								onCancel={replacing ? () => setReplacing(false) : undefined}
							/>
						) : confirming ? (
							<div className="flex flex-col gap-4">
								<p className="text-sm">{t("remove_confirm", { provider: info.title })}</p>
								<div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
									<Button
										type="button"
										variant="ghost"
										disabled={disconnect.isPending}
										onClick={() => setConfirming(false)}
									>
										{t("cancel")}
									</Button>
									<Button
										type="button"
										variant="destructive"
										className="relative"
										disabled={disconnect.isPending}
										onClick={removeKey}
									>
										<span className={disconnect.isPending ? "opacity-0" : ""}>{t("remove")}</span>
										{disconnect.isPending && <Spinner size="xs" className="absolute" />}
									</Button>
								</div>
							</div>
						) : (
							<div className="flex flex-col gap-4">
								<div className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2.5">
									<span className="text-sm text-muted-foreground">{t("key")}</span>
									<span className="font-mono text-sm">{own?.key_mask}</span>
								</div>
								{own?.project_id && (
									<div className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2.5">
										<span className="text-sm text-muted-foreground">{t("project")}</span>
										<span className="min-w-0 truncate font-mono text-sm">{own.project_id}</span>
									</div>
								)}
								<div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
									<Button
										type="button"
										variant="ghost"
										className="text-muted-foreground hover:text-destructive"
										onClick={() => setConfirming(true)}
									>
										{t("remove")}
									</Button>
									<Button
										type="button"
										variant="outline"
										onClick={() => {
											setError(null);
											setReplacing(true);
										}}
									>
										{t("replace_key")}
									</Button>
									{/* A key kept with a choice of the server's, which this server
									    no longer has: it is used only once the person says so. */}
									{!connection.server_key && connection.uses !== "own" && (
										<Button type="button" disabled={choose.isPending} onClick={() => pick("own")}>
											{t("use_own")}
										</Button>
									)}
								</div>
							</div>
						))}
				</DialogContent>
			</Dialog>
		</>
	);
}
