"use client";

import { useEffect, useState } from "react";
import { AgentKeyStep } from "@/components/mcp/agent-key-step";
import { AgentSetupTabs } from "@/components/mcp/agent-setup-tabs";
import { useIsSelfHosted } from "@/components/providers/runtime-config";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
} from "@/components/ui/dialog";
import { BRAND } from "@/lib/brand";
import { publicBackendBaseUrl } from "@/lib/env-config";
import { cn } from "@/lib/utils";

/** The Model Context Protocol mark, drawn in the current text colour. */
export function McpIcon({ className }: { className?: string }) {
	return (
		<span
			aria-hidden="true"
			className={cn("size-3.5 shrink-0 bg-current", className)}
			style={{
				mask: "url('/connectors/modelcontextprotocol.svg') center / contain no-repeat",
				WebkitMask: "url('/connectors/modelcontextprotocol.svg') center / contain no-repeat",
			}}
		/>
	);
}

/**
 * The MCP setup guide. Every agent connects with an API key: make one here
 * (turning API access on with the same click when it is off, since a key is
 * refused while it is off), then pick the agent and copy its config, which
 * carries the new key. Opened from "Connect your agent" in the account menu
 * and from Settings, API access, so it has no trigger of its own.
 *
 * `apiKey` is a key the opener has just made and still holds (Settings, API
 * access, right after Create); `onKeyCreated` tells the opener a key was made
 * here, so a list of keys it shows can be read again.
 */
export function ConnectAgentDialog({
	open,
	onOpenChange,
	apiKey,
	onKeyCreated,
}: {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	apiKey?: string | null;
	onKeyCreated?: () => void;
}) {
	// The key is held only while the dialog is open: it is shown once, and a
	// closed dialog that kept it would show it again on the next open.
	const [key, setKey] = useState<string | null>(apiKey ?? null);
	useEffect(() => {
		setKey(open ? (apiKey ?? null) : null);
	}, [open, apiKey]);
	// This dialog only ever renders inside the app, where the provider is
	// present — unlike the shared tabs component, which the public
	// /mcp-server page prerenders without one.
	const selfHosted = useIsSelfHosted();
	// This deployment runs its own MCP server behind the same host.
	const remoteUrl = typeof window === "undefined" ? undefined : `${window.location.origin}/mcp`;
	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="max-h-[85vh] min-w-0 overflow-x-hidden overflow-y-auto sm:max-w-2xl">
				<DialogHeader>
					<DialogTitle>Connect your agent to {BRAND.name}</DialogTitle>
					<DialogDescription className="sr-only">
						Create an API key, then paste your agent's setup.
					</DialogDescription>
				</DialogHeader>
				<AgentKeyStep
					apiKey={key}
					onCreated={(created) => {
						setKey(created);
						onKeyCreated?.();
					}}
				/>
				<section className="min-w-0 space-y-3">
					<AgentSetupTabs
						options={{ baseUrl: publicBackendBaseUrl(), remoteUrl, apiKey: key ?? undefined }}
						selfHosted={selfHosted}
					/>
				</section>
			</DialogContent>
		</Dialog>
	);
}
