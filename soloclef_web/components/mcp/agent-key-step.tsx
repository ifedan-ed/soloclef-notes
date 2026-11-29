"use client";

import { Check, Copy, KeyRound } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import {
	useAccountSettings,
	useUpdateAccountSettings,
} from "@/features/account-settings/hooks/use-account-settings";
import { patsApiService } from "@/lib/apis/pats-api.service";
import { copyToClipboard } from "@/lib/utils";

/**
 * The label a key made here is listed under in Settings, API access: the
 * day it was made, so a person can tell agent keys apart and delete one.
 */
function agentKeyLabel(now: Date): string {
	return `Agent key, ${now.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" })}`;
}

/**
 * Step one of connecting an agent: a key that works. A new key is refused
 * while the account's API access is off (users.api_access_enabled, off for a
 * new account), so when it is off the one button turns it on and makes the
 * key in the same click, and says so. The key is shown once, here, and handed
 * to `onCreated` so the setup snippets below can carry it.
 */
export function AgentKeyStep({
	apiKey,
	onCreated,
}: {
	apiKey: string | null;
	onCreated: (key: string) => void;
}) {
	const settings = useAccountSettings();
	const update = useUpdateAccountSettings();
	const [creating, setCreating] = useState(false);
	const [copied, setCopied] = useState(false);

	const accessOn = settings.data?.api_access_enabled === true;

	const create = async () => {
		setCreating(true);
		try {
			// Access first: a key made while it stays off would be useless, and
			// the button promised both.
			if (!accessOn) await update.mutateAsync({ api_access_enabled: true });
			const created = await patsApiService.createPat({
				label: agentKeyLabel(new Date()),
				// An agent set up here is given the whole account, as the
				// steps it is shown assume; a narrower key is made in
				// Settings, API access.
				access: "all",
				tools: [],
			});
			onCreated(created.token);
		} catch (error) {
			toast.error(error instanceof Error ? error.message : "Could not create the API key");
		} finally {
			setCreating(false);
		}
	};

	const copy = async () => {
		if (!apiKey) return;
		if (await copyToClipboard(apiKey)) {
			setCopied(true);
			setTimeout(() => setCopied(false), 2000);
		}
	};

	if (settings.isLoading) {
		return <Skeleton className="h-[60px] w-full min-w-0 rounded-lg" />;
	}

	if (apiKey) {
		return (
			<div className="min-w-0 space-y-1.5" data-testid="agent-key-created">
				<div className="flex min-w-0 items-center gap-2 rounded-lg border bg-muted/40 p-2 pl-3">
					<KeyRound className="size-4 shrink-0 text-muted-foreground" />
					<code className="min-w-0 flex-1 truncate font-mono text-xs">{apiKey}</code>
					<Button
						variant="ghost"
						size="sm"
						className="size-7 shrink-0 p-0"
						onClick={copy}
						aria-label={copied ? "Key copied" : "Copy key"}
					>
						{copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
					</Button>
				</div>
				<p className="text-xs text-muted-foreground">
					Shown once. It is already in the setup below.
				</p>
			</div>
		);
	}

	return (
		<div
			className="flex min-w-0 flex-col gap-3 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between"
			data-testid="agent-key-step"
		>
			<div className="flex min-w-0 items-center gap-3">
				<span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted">
					<KeyRound className="size-4 text-muted-foreground" />
				</span>
				<div className="min-w-0">
					<p className="text-sm font-medium">API key</p>
					<p className="flex items-center gap-1.5 text-xs text-muted-foreground">
						<span
							aria-hidden="true"
							className={`size-1.5 rounded-full ${accessOn ? "bg-emerald-500" : "bg-amber-500"}`}
						/>
						{accessOn ? "API access is on" : "API access is off"}
					</p>
				</div>
			</div>
			<Button
				size="sm"
				onClick={create}
				disabled={creating || settings.isError}
				className="relative shrink-0 self-start sm:self-auto"
			>
				<span className={creating ? "opacity-0" : ""}>
					{accessOn ? "Create key" : "Turn on and create key"}
				</span>
				{creating && <Spinner size="xs" className="absolute" />}
			</Button>
		</div>
	);
}
