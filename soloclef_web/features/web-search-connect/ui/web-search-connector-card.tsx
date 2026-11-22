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
import { Spinner } from "@/components/ui/spinner";
import { replaceAddressQuery } from "@/lib/routing/replace-query";
import { connectionOf } from "../api/web-search-connect-api";
import { useWebSearchConnections } from "../hooks/use-web-search-connections";
import {
	CONNECT_PARAM,
	providerToConnect,
	WEB_SEARCH_PROVIDER_INFO,
	type WebSearchProvider,
} from "../model/web-search-providers";
import { WebSearchKeyForm } from "./web-search-key-form";

/**
 * Exa, Tavily or Browserbase on the Connectors page. In user mode the card
 * opens a dialog with the key field (and Browserbase's project), or, once
 * connected, the key's mask with Replace and Disconnect. In server mode the
 * key is the server's: the card says so and has no action and no dialog,
 * so nothing of the key can be seen or changed. A provider the server does
 * not offer (Browserbase off) has no card. `?connect=<provider>` (from the
 * research box's "Connect") opens the dialog with the cursor in the field.
 */
export function WebSearchConnectorCard({ provider }: { provider: WebSearchProvider }) {
	const t = useTranslations("web_search_connect");
	const info = WEB_SEARCH_PROVIDER_INFO[provider];
	const { connections, connect, disconnect } = useWebSearchConnections();
	const connection = connectionOf(connections, provider);
	const [open, setOpen] = useState(false);
	const [replacing, setReplacing] = useState(false);
	const [confirming, setConfirming] = useState(false);
	const [error, setError] = useState<string | null>(null);

	const params = useSearchParams();
	const asked = providerToConnect(new URLSearchParams(params.toString())) === provider;
	const userMode = connection?.mode === "user";
	useEffect(() => {
		if (!asked || connection === undefined) return;
		// Only a provider the account can connect opens; the marker is
		// dropped either way.
		if (connection?.mode === "user") setOpen(true);
		// Said once: a reload or a back-navigation does not reopen it.
		const next = new URLSearchParams(params.toString());
		next.delete(CONNECT_PARAM);
		replaceAddressQuery(next.toString());
	}, [asked, params, connection]);

	const openDialog = () => {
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
					toast.success(t("connected_toast", { provider: info.title }));
					setReplacing(false);
					setOpen(false);
				},
				onError: (cause) =>
					setError(cause instanceof Error && cause.message ? cause.message : t("connect_failed")),
			}
		);
	};

	const removeKey = () => {
		disconnect.mutate(provider, {
			onSuccess: () => {
				toast.success(t("disconnected_toast", { provider: info.title }));
				setConfirming(false);
				setOpen(false);
			},
			onError: () => toast.error(t("disconnect_failed", { provider: info.title })),
		});
	};

	// Not offered here (null), or the list not yet in: no card rather than
	// a card that changes its mind.
	if (!connection) return null;
	if (!userMode) {
		return (
			<ConnectorCard
				testId={`web-search-card-${provider}`}
				title={info.title}
				connectorType={info.connectorType}
				status={t("server_provided")}
				tone="connected"
			/>
		);
	}

	const mask = connection.key_mask ?? "••••";
	const showForm = !connection.connected || replacing;
	const browser = info.needsProject;

	return (
		<>
			<ConnectorCard
				testId={`web-search-card-${provider}`}
				title={info.title}
				connectorType={info.connectorType}
				status={connection.connected ? t("connected_mask", { mask }) : t("card_status")}
				tone={connection.connected ? "connected" : "muted"}
				actionLabel={connection.connected ? t("manage") : t("connect")}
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
							{browser
								? t("card_description_browser")
								: t("card_description", { provider: info.title })}
						</DialogDescription>
					</DialogHeader>
					{showForm ? (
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
							<p className="text-sm">
								{browser
									? t("disconnect_confirm_browser")
									: t("disconnect_confirm", { provider: info.title })}
							</p>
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
									<span className={disconnect.isPending ? "opacity-0" : ""}>{t("disconnect")}</span>
									{disconnect.isPending && <Spinner size="xs" className="absolute" />}
								</Button>
							</div>
						</div>
					) : (
						<div className="flex flex-col gap-4">
							<div className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2.5">
								<span className="text-sm text-muted-foreground">{t("key")}</span>
								<span className="font-mono text-sm">{mask}</span>
							</div>
							{connection.project_id && (
								<div className="flex items-center justify-between gap-3 rounded-lg border border-border px-3 py-2.5">
									<span className="text-sm text-muted-foreground">{t("project")}</span>
									<span className="min-w-0 truncate font-mono text-sm">{connection.project_id}</span>
								</div>
							)}
							<div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
								<Button
									type="button"
									variant="ghost"
									className="text-muted-foreground hover:text-destructive"
									onClick={() => setConfirming(true)}
								>
									{t("disconnect")}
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
							</div>
						</div>
					)}
				</DialogContent>
			</Dialog>
		</>
	);
}
