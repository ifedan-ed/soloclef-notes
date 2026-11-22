"use client";

import { useTranslations } from "next-intl";
import { ConnectorCard } from "@/components/assistant-ui/connector-popup/components/connector-card";
import { EnumConnectorName } from "@/contracts/enums/connector";
import { useGoogleDriveConnect } from "../hooks/use-google-drive-connect";
import { useGoogleDriveConnection } from "../hooks/use-google-drive-connection";
import { useGoogleDriveReturn } from "../hooks/use-google-drive-return";

/**
 * Google Drive on the Connectors page: Connect goes to Google's consent
 * page; once connected, Manage opens the connection. A server without
 * Google's client shows no card at all (nothing a person can do about it),
 * unless a connection made before is still there to manage.
 */
export function GoogleDriveConnectorCard({
	onManage,
	isIndexing = false,
}: {
	onManage: (connectorId: number) => void;
	isIndexing?: boolean;
}) {
	const t = useTranslations("google_drive_connect");
	const { connection, isConnected, refresh } = useGoogleDriveConnection();
	useGoogleDriveReturn(refresh);
	const { start, starting } = useGoogleDriveConnect();
	const configured = connection?.configured !== false;
	if (!connection || (!configured && !isConnected)) return null;

	const connectorId = connection.connector_id;
	return (
		<ConnectorCard
			testId="google-drive-connector-card"
			title={t("title")}
			connectorType={EnumConnectorName.GOOGLE_DRIVE_CONNECTOR}
			status={
				!isConnected
					? t("card_description")
					: connection.needs_reconnect
						? t("card_needs_reconnect")
						: isIndexing
							? t("syncing")
							: connection.account_email
								? t("connected_as", { email: connection.account_email })
								: t("connected")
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
			pending={starting}
			onAction={
				isConnected
					? connectorId != null
						? () => onManage(connectorId)
						: undefined
					: configured
						? start
						: undefined
			}
		/>
	);
}
