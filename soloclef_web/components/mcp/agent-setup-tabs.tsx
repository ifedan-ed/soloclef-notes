"use client";

import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { BRAND } from "@/lib/brand";
import {
	API_KEY_PLACEHOLDER,
	BASE_URL_PLACEHOLDER,
	DEFAULT_SERVER_COMMAND,
	MCP_CLIENTS,
	type McpSnippetOptions,
	type McpTransport,
	REMOTE_URL,
} from "@/lib/mcp/clients";

function CopyButton({ text }: { text: string }) {
	const [copied, setCopied] = useState(false);

	const handleCopy = async () => {
		try {
			await navigator.clipboard.writeText(text);
			setCopied(true);
			setTimeout(() => setCopied(false), 2000);
		} catch {
			// Clipboard unavailable (permissions/insecure context); nothing to recover.
		}
	};

	return (
		<Button
			variant="ghost"
			size="sm"
			className="absolute top-2 right-2 size-7 p-0"
			onClick={handleCopy}
			aria-label={copied ? "Configuration copied" : "Copy configuration"}
		>
			{copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
		</Button>
	);
}

const TRANSPORTS: { id: McpTransport; label: string; hint: string }[] = [
	{ id: "remote", label: "Remote", hint: "this server, nothing to install" },
	{ id: "stdio", label: "Self-host", hint: `runs against this ${BRAND.name}` },
];

/**
 * Per-agent MCP setup instructions as tabs: pick a client, then Remote or
 * Self-host, and copy its exact config. The in-app connect dialog renders it;
 * `options` fills in this server's real values where the caller has them.
 *
 * `selfHosted` is a prop because the dialog knows the answer and passes it.
 */
export function AgentSetupTabs({
	options,
	selfHosted = false,
}: {
	options?: Partial<McpSnippetOptions>;
	selfHosted?: boolean;
}) {
	// Remote needs an MCP endpoint on this server. A deployment that serves its
	// own /mcp passes it as remoteUrl, and then Remote is the easiest option;
	// without one, a self-hosted server opens on Self-host, the config that
	// works here.
	const ownRemote = Boolean(options?.remoteUrl);
	const [transport, setTransport] = useState<McpTransport>(
		selfHosted && !ownRemote ? "stdio" : "remote"
	);

	const resolved: McpSnippetOptions = {
		remoteUrl: options?.remoteUrl || REMOTE_URL,
		apiKey: options?.apiKey || API_KEY_PLACEHOLDER,
		// Unset, the address is a placeholder that looks unset, never some
		// other server's address.
		baseUrl: options?.baseUrl || BASE_URL_PLACEHOLDER,
		serverCommand: options?.serverCommand || DEFAULT_SERVER_COMMAND,
	};

	// With no MCP endpoint here, Remote cannot work, so it is not offered:
	// an option that cannot work is worse than no option.
	const transports =
		selfHosted && !ownRemote ? TRANSPORTS.filter((t) => t.id === "stdio") : TRANSPORTS;
	const active = transports.find((t) => t.id === transport) ?? transports[0];

	return (
		<div className="min-w-0 space-y-4">
			<div className="flex flex-wrap items-center gap-3">
				<div className="inline-flex rounded-lg border bg-muted/40 p-0.5">
					{transports.map((t) => (
						<Button
							key={t.id}
							variant={t.id === transport ? "secondary" : "ghost"}
							size="sm"
							className="h-7 px-3 text-xs"
							onClick={() => setTransport(t.id)}
							aria-pressed={t.id === transport}
						>
							{t.label}
						</Button>
					))}
				</div>
				<span className="text-xs text-muted-foreground">{active.hint}</span>
			</div>

			<Tabs defaultValue={MCP_CLIENTS[0].id} className="min-w-0 w-full">
				<div className="w-full max-w-full overflow-x-auto overscroll-x-contain">
					<TabsList className="flex h-auto w-max min-w-full flex-nowrap justify-start gap-1">
						{MCP_CLIENTS.map((client) => (
							<TabsTrigger key={client.id} value={client.id}>
								{client.label}
							</TabsTrigger>
						))}
					</TabsList>
				</div>
				{MCP_CLIENTS.map((client) => {
					const snippet = client[transport];
					const config = snippet.build(resolved);
					return (
						<TabsContent key={client.id} value={client.id} className="min-w-0 space-y-3">
							<ol className="list-decimal space-y-1 pl-5 text-sm leading-relaxed text-muted-foreground">
								{snippet.steps.map((step) => (
									<li key={step}>{step}</li>
								))}
							</ol>
							<div>
								<p className="mb-1.5 font-mono text-xs text-muted-foreground">
									{snippet.configFile}
								</p>
								<div className="relative">
									<CopyButton text={config} />
									<pre className="overflow-x-auto rounded-lg border bg-muted/50 p-4 pr-12 font-mono text-xs leading-relaxed">
										<code>{config}</code>
									</pre>
								</div>
							</div>
						</TabsContent>
					);
				})}
			</Tabs>
		</div>
	);
}
