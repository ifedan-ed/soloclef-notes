"use client";

import { useTranslations } from "next-intl";
import { toast } from "sonner";
import { ConnectorCard } from "@/components/assistant-ui/connector-popup/components/connector-card";
import { EnumConnectorName } from "@/contracts/enums/connector";
import { useNextcloudConnection } from "../hooks/use-nextcloud-connection";
import { useNextcloudLogin } from "../hooks/use-nextcloud-login";
import { NextcloudLoginPanel } from "./nextcloud-login-panel";

/**
 * Nextcloud on the Connectors page: Connect starts the Login Flow, whose
 * sign-in link and wait show inside the card until it ends; once connected,
 * Manage opens the connection. A server without Nextcloud shows no card.
 */
export function NextcloudConnectorCard({
	onManage,
	isIndexing = false,
}: {
	onManage: (connectorId: number) => void;
	isIndexing?: boolean;
}) {
	const t = useTranslations("nextcloud_connect");
	const { connection, isConnected, refresh } = useNextcloudConnection();
	const login = useNextcloudLogin((next) => {
		toast.success(t("connected_toast"));
		void refresh(next);
		login.reset();
	});
	if (!connection || !connection.configured) return null;
	const server = connection.server ?? "";
	const connectorId = connection.connector_id;
	const busy = login.state.phase === "starting" || login.state.phase === "waiting";

	return (
		<ConnectorCard
			testId="nextcloud-connector-card"
			title={t("title")}
			connectorType={EnumConnectorName.NEXTCLOUD_CONNECTOR}
			status={
				!isConnected || !connection.account
					? t("card_description", { server })
					: connection.needs_reconnect
						? t("card_needs_reconnect")
						: isIndexing
							? t("syncing")
							: t("connected_as", { name: connection.account.display_name })
			}
			tone={
				!isConnected
					? "muted"
					: connection.needs_reconnect
						? "attention"
						: isIndexing
							? "busy"
							: "connected"
			}
			actionLabel={isConnected ? t("manage") : t("connect")}
			pending={busy}
			onAction={
				isConnected ? (connectorId != null ? () => onManage(connectorId) : undefined) : login.start
			}
		>
			<NextcloudLoginPanel
				state={login.state}
				server={server}
				onCancel={login.cancel}
				onRetry={login.start}
			/>
		</ConnectorCard>
	);
}
