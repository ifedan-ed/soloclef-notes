"use client";

import { Plus, Search, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ReactNode, useCallback, useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";
import { EnumConnectorName } from "@/contracts/enums/connector";
import type { SearchSourceConnector } from "@/contracts/types/connector.types";
import { GoogleDriveConnectorCard } from "@/features/google-drive-connect/ui/google-drive-connector-card";
import { MailConnectorCard } from "@/features/mail-connect/ui/mail-connector-card";
import { useMcpOAuthReturn } from "@/features/mcp-server-form/hooks/use-mcp-oauth-return";
import { NextcloudConnectorCard } from "@/features/nextcloud-connect/ui/nextcloud-connector-card";
import {
	WEB_SEARCH_PROVIDER_INFO,
	WEB_SEARCH_PROVIDERS,
} from "@/features/web-search-connect/model/web-search-providers";
import { WebSearchConnectorCard } from "@/features/web-search-connect/ui/web-search-connector-card";
import { useEditableConnector } from "@/hooks/use-editable-connector";
import { cacheKeys } from "@/lib/query-client/cache-keys";
import { queryClient } from "@/lib/query-client/client";
import { ConnectorCard } from "./components/connector-card";
import { ConnectorConnectView } from "./connector-configs/views/connector-connect-view";
import { ConnectorEditView } from "./connector-configs/views/connector-edit-view";
import { IndexingConfigurationView } from "./connector-configs/views/indexing-configuration-view";
import { connectsNothing } from "./constants/connector-constants";
import { useConnectorDialog } from "./hooks/use-connector-dialog";
import { useConnectorRows } from "./hooks/use-connector-rows";
import { connectorDisplayName, matchesQuery } from "./utils/connector-search";

/**
 * Settings, Connectors: every connector as one card (icon, name, one status
 * line, one action), in groups a person thinks in: Files, Mail, Web, and
 * their own MCP servers. A card's action opens its own dialog (mail, web
 * search keys) or a side sheet with the connection's settings (Drive,
 * Nextcloud, MCP servers), so the page itself never fills with forms.
 *
 * The connection flows (connect, edit, first indexing) are the existing
 * views driven by useConnectorDialog; this page only decides where they
 * show: in the sheet, closed by the sheet's own close or the view's Back.
 */
export function ConnectorsSection() {
	const t = useTranslations("connectors_page");
	const [query, setQuery] = useState("");

	const {
		indexingConfig,
		indexingConnector,
		indexingConnectorConfig,
		editingConnector,
		connectingConnectorType,
		isCreatingConnector,
		startDate,
		endDate,
		isStartingIndexing,
		isSaving,
		isDisconnecting,
		periodicEnabled,
		frequencyMinutes,
		enableVisionLlm,
		allConnectors,
		setPeriodicEnabled,
		setFrequencyMinutes,
		setEnableVisionLlm,
		handleOpenChange,
		handleConnectNonOAuth,
		handleSubmitConnectForm,
		handleStartIndexing,
		handleStartEdit,
		handleSaveConnector,
		handleDisconnectConnector,
		handleBackFromConnect,
		handleQuickIndexConnector,
		connectorConfig,
		setConnectorConfig,
		setIndexingConnectorConfig,
		setConnectorName,
	} = useConnectorDialog();

	// The REST list is every connection of the account, kept fresh by the
	// change stream (`connectors`, features/live-changes).
	const connectors = useMemo(
		() => ((allConnectors ?? []) as SearchSourceConnector[]).filter((c) => !connectsNothing(c)),
		[allConnectors]
	);
	const refreshConnectors = async () => {
		await queryClient.invalidateQueries({ queryKey: cacheKeys.connectors.all() });
	};

	// Back from an MCP server's OAuth sign-in: the list is asked again (the
	// server is now signed in) and the server's sheet opens once it is listed.
	const [returnedServerId, setReturnedServerId] = useState<number | null>(null);
	const onOAuthReturn = useCallback((connectorId: number | null) => {
		void queryClient.invalidateQueries({ queryKey: cacheKeys.connectors.all() });
		setReturnedServerId(connectorId);
	}, []);
	useMcpOAuthReturn(onOAuthReturn);
	useEffect(() => {
		if (returnedServerId === null) return;
		const server = connectors.find((c) => c.id === returnedServerId);
		if (!server) return;
		setReturnedServerId(null);
		handleStartEdit(server);
	}, [returnedServerId, connectors, handleStartEdit]);

	const { indexingConnectorIds, startIndexing, stopIndexing } = useConnectorRows(connectors);
	const editable = useEditableConnector(editingConnector);

	const byType = (type: string) => connectors.filter((c) => c.connector_type === type);
	const isIndexing = (type: string) => byType(type).some((c) => indexingConnectorIds.has(c.id));
	const manageById = (connectorId: number) => {
		const connector = connectors.find((c) => c.id === connectorId);
		if (connector) handleStartEdit(connector);
	};
	const mcpServers = byType(EnumConnectorName.MCP_CONNECTOR);
	// Web pages is retired: a connection made before still gets its card,
	// so it can be managed and removed; nobody can add a new one here.
	const webPages = byType(EnumConnectorName.WEBCRAWLER_CONNECTOR);

	const flowView = ((): ReactNode => {
		if (connectingConnectorType) {
			return (
				<ConnectorConnectView
					connectorType={connectingConnectorType}
					onSubmit={(formData) => handleSubmitConnectForm(formData, startIndexing)}
					onBack={handleBackFromConnect}
					isSubmitting={isCreatingConnector}
				/>
			);
		}
		if (editingConnector && editable) {
			return (
				<ConnectorEditView
					connector={{
						...editable.connector,
						config: connectorConfig || editable.connector.config,
						name: editingConnector.name,
						last_indexed_at:
							connectors.find((c) => c.id === editingConnector.id)?.last_indexed_at ??
							editingConnector.last_indexed_at,
					}}
					periodicEnabled={periodicEnabled}
					frequencyMinutes={frequencyMinutes}
					enableVisionLlm={enableVisionLlm}
					isSaving={isSaving}
					isDisconnecting={isDisconnecting}
					isIndexing={indexingConnectorIds.has(editingConnector.id)}
					configPending={editable.pending}
					onPeriodicEnabledChange={setPeriodicEnabled}
					onFrequencyChange={setFrequencyMinutes}
					onEnableVisionLlmChange={setEnableVisionLlm}
					onSave={() => handleSaveConnector(() => refreshConnectors(), startIndexing)}
					onDisconnect={() => handleDisconnectConnector(() => refreshConnectors())}
					onQuickIndex={(() => {
						const cfg = connectorConfig || editingConnector.config;
						const isDrive =
							editingConnector.connector_type === EnumConnectorName.GOOGLE_DRIVE_CONNECTOR;
						const hasDriveItems = isDrive
							? ((cfg?.selected_folders as unknown[]) ?? []).length > 0 ||
								((cfg?.selected_files as unknown[]) ?? []).length > 0
							: true;
						if (!hasDriveItems) return undefined;
						return () => {
							startIndexing(editingConnector.id);
							handleQuickIndexConnector(
								editingConnector.id,
								editingConnector.connector_type,
								stopIndexing,
								startDate,
								endDate
							);
						};
					})()}
					onConfigChange={setConnectorConfig}
					onNameChange={setConnectorName}
				/>
			);
		}
		if (indexingConfig) {
			return (
				<IndexingConfigurationView
					config={indexingConfig}
					connector={
						indexingConnector
							? {
									...indexingConnector,
									config: indexingConnectorConfig || indexingConnector.config,
								}
							: undefined
					}
					periodicEnabled={periodicEnabled}
					frequencyMinutes={frequencyMinutes}
					enableVisionLlm={enableVisionLlm}
					isStartingIndexing={isStartingIndexing}
					onPeriodicEnabledChange={setPeriodicEnabled}
					onFrequencyChange={setFrequencyMinutes}
					onEnableVisionLlmChange={setEnableVisionLlm}
					onConfigChange={setIndexingConnectorConfig}
					onStartIndexing={() => {
						if (indexingConfig.connectorId) startIndexing(indexingConfig.connectorId);
						handleStartIndexing(() => refreshConnectors());
					}}
				/>
			);
		}
		return null;
	})();

	const addMcpServer = () => {
		handleOpenChange(false);
		handleConnectNonOAuth?.(EnumConnectorName.MCP_CONNECTOR);
	};

	// What the search keeps: a card whose name, or the words it is found by,
	// hold the query. Mail and the web search cards decide for themselves
	// (a mailbox's address finds the Mail card).
	const shows = (...words: string[]) => matchesQuery(query, words);
	const files = [
		shows("Google Drive", "files", "drive", "google") && (
			<GoogleDriveConnectorCard
				key="drive"
				onManage={manageById}
				isIndexing={isIndexing(EnumConnectorName.GOOGLE_DRIVE_CONNECTOR)}
			/>
		),
		shows("Hearth", "WebDAV", "Nextcloud", "files", "cloud") && (
			<NextcloudConnectorCard
				key="nextcloud"
				onManage={manageById}
				isIndexing={isIndexing(EnumConnectorName.NEXTCLOUD_CONNECTOR)}
			/>
		),
		...webPages
			.filter((c) => shows(c.name, "web pages", "crawler"))
			.map((c) => (
				<ConnectorCard
					key={`web-${c.id}`}
					title={connectorDisplayName(c.name)}
					connectorType={c.connector_type}
					status={c.enabled ? t("status_on") : t("status_off")}
					tone={c.enabled ? "connected" : "muted"}
					actionLabel={t("manage")}
					actionVariant="outline"
					onAction={() => handleStartEdit(c)}
				/>
			)),
	].filter(Boolean);
	const web = WEB_SEARCH_PROVIDERS.filter((provider) =>
		shows(WEB_SEARCH_PROVIDER_INFO[provider].title, "web", "search", "browser", "key")
	).map((provider) => <WebSearchConnectorCard key={provider} provider={provider} />);
	const servers = mcpServers
		.filter((c) => shows(c.name, "mcp", "server", "tools"))
		.map((c) => (
			<ConnectorCard
				key={`mcp-${c.id}`}
				testId="mcp-server-card"
				title={connectorDisplayName(c.name)}
				connectorType={c.connector_type}
				status={c.enabled ? t("status_on") : t("status_off")}
				tone={c.enabled ? "connected" : "muted"}
				actionLabel={t("manage")}
				actionVariant="outline"
				onAction={() => handleStartEdit(c)}
			/>
		));
	const showMcpGroup = servers.length > 0 || shows("mcp", "server", "tools", t("mcp_title"));

	return (
		<section className="flex w-full max-w-5xl flex-col gap-8 pb-10">
			{/* No heading of its own: Settings already titles the page. */}
			<div className="flex flex-col gap-3 sm:flex-row sm:items-center">
				<div className="relative flex-1">
					<Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
					<Input
						type="text"
						autoComplete="off"
						placeholder={t("search")}
						aria-label={t("search")}
						className="h-10 pl-9 pr-9"
						value={query}
						onChange={(e) => setQuery(e.target.value)}
					/>
					{query && (
						<Button
							variant="ghost"
							size="icon"
							type="button"
							onClick={() => setQuery("")}
							className="absolute right-1.5 top-1/2 size-7 -translate-y-1/2 text-muted-foreground"
							aria-label={t("clear_search")}
						>
							<X className="size-4" />
						</Button>
					)}
				</div>
				<Button type="button" className="h-10" onClick={addMcpServer} data-testid="add-mcp-server">
					<Plus data-icon="inline-start" />
					{t("add_mcp")}
				</Button>
			</div>

			{/* The groups, and the line shown when the search leaves no card:
			    cards hide themselves (a server without Drive draws none), so
			    "nothing left" is read from the page itself with :has. */}
			<div className="flex flex-col gap-8 [&:not(:has([data-tone],[data-add-mcp]))>[data-empty]]:block">
				<p data-empty className="hidden py-16 text-center text-sm text-muted-foreground">
					{t("no_results")}
				</p>
				<Group title={t("files")} cards={files} />
				<Group title={t("mail")} cards={[<MailConnectorCard key="mail" query={query} />]} />
				<Group title={t("web")} cards={web} />
				{showMcpGroup && (
					<section className="flex flex-col gap-3" aria-label={t("mcp_title")}>
						<div className="flex flex-col gap-0.5 sm:flex-row sm:items-baseline sm:gap-2">
							<h3 className="text-sm font-medium text-muted-foreground">{t("mcp_title")}</h3>
							<p className="text-xs text-muted-foreground/80">{t("mcp_hint")}</p>
						</div>
						<div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] gap-3">
							{servers}
							{/* The group's empty state; with servers listed, the page's own
							    Add MCP server button adds another. */}
							{servers.length === 0 && (
								<button
									type="button"
									data-add-mcp
									onClick={addMcpServer}
									className="flex min-h-[4.75rem] items-center gap-3 rounded-xl border border-dashed border-border p-4 text-left transition-colors hover:border-foreground/30 hover:bg-muted/30"
								>
									<span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-muted/60">
										<Plus className="size-5 text-muted-foreground" />
									</span>
									<span className="min-w-0">
										<span className="block text-sm font-medium">{t("add_mcp")}</span>
									</span>
								</button>
							)}
						</div>
					</section>
				)}
			</div>

			<Sheet open={flowView !== null} onOpenChange={(open) => !open && handleOpenChange(false)}>
				<SheetContent
					side="right"
					className="w-full gap-0 overflow-y-auto p-4 sm:max-w-xl sm:p-6"
					data-testid="connector-sheet"
				>
					<SheetTitle className="sr-only">{t("sheet_title")}</SheetTitle>
					<SheetDescription className="sr-only">{t("sheet_title")}</SheetDescription>
					{flowView}
				</SheetContent>
			</Sheet>
		</section>
	);
}

/**
 * One group of cards under its heading. Cards decide themselves whether
 * they show (a server without Google Drive draws no Drive card), so a group
 * whose cards all chose not to is empty in the DOM; `:has` hides it then.
 */
function Group({ title, cards }: { title: string; cards: ReactNode[] }) {
	if (cards.length === 0) return null;
	return (
		<section className="flex flex-col gap-3 [&:not(:has([data-tone]))]:hidden" aria-label={title}>
			<h3 className="text-sm font-medium text-muted-foreground">{title}</h3>
			<div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] gap-3">
				{cards}
			</div>
		</section>
	);
}
