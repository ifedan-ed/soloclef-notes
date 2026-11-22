"use client";

import { ChevronLeft, ChevronRight, Unplug, Upload } from "lucide-react";
import { type ReactNode, useCallback, useRef, useState } from "react";
import type { ConnectorRow } from "@/components/assistant-ui/connector-popup/hooks/use-connector-rows";
import { ConnectorRowStatus } from "@/components/assistant-ui/connector-popup/your-connectors/connector-row-status";
import { Button } from "@/components/ui/button";
import {
	Drawer,
	DrawerContent,
	DrawerHandle,
	DrawerHeader,
	DrawerTitle,
	DrawerTrigger,
} from "@/components/ui/drawer";
import { getConnectorIcon } from "@/contracts/enums/connectorIcons";
import { cn } from "@/lib/utils";

interface ComposerAddMenuDrawerProps {
	/** The `+` button; rendered as the drawer trigger. */
	trigger: ReactNode;
	onUploadFiles: () => void;
	/** Connected connectors: one row per type, with live indexing health (`useConnectorRows`). */
	connectorRows: ConnectorRow[];
	/** Open a connector's manage view (deep-links via importConnectorRequestAtom). */
	onSelectConnector: (row: ConnectorRow) => void;
}

/**
 * Mobile "+" menu. A single vaul drawer that behaves like a flat list at the
 * root and drills into submenus in place (each level replaces the previous,
 * with a back button) rather than nesting overlays — the touch-friendly
 * equivalent of the desktop dropdown submenus. Screen state is a small push/pop
 * stack; closing the drawer resets it to the root. The tools are not here:
 * they have their own control beside it (ComposerToolsMenu).
 */
type Screen = { kind: "root" } | { kind: "connectors" };

/**
 * What the in-chat MCP submenu says when no server is connected. The menu
 * holds no link to the connectors settings: that left the chat mid-question.
 * Shared with the desktop dropdown (thread.tsx) so the two say the same.
 */
export const NO_MCP_SERVERS = "No MCP servers connected.";

const ROW =
	"flex w-full items-center gap-3 px-4 py-3 text-sm hover:bg-accent hover:text-accent-foreground transition-colors";

export function ComposerAddMenuDrawer({
	trigger,
	onUploadFiles,
	connectorRows,
	onSelectConnector,
}: ComposerAddMenuDrawerProps) {
	const [open, setOpen] = useState(false);
	const [stack, setStack] = useState<Screen[]>([{ kind: "root" }]);
	// Slide direction: forward on push, back on pop — drives the enter animation.
	const dirRef = useRef<"forward" | "back">("forward");
	const current = stack[stack.length - 1];

	const push = useCallback((screen: Screen) => {
		dirRef.current = "forward";
		setStack((prev) => [...prev, screen]);
	}, []);
	const pop = useCallback(() => {
		dirRef.current = "back";
		setStack((prev) => (prev.length > 1 ? prev.slice(0, -1) : prev));
	}, []);

	const handleOpenChange = useCallback((next: boolean) => {
		setOpen(next);
		// Reset to root when closed so the next open starts fresh.
		if (!next) {
			dirRef.current = "forward";
			setStack([{ kind: "root" }]);
		}
	}, []);

	const close = useCallback(() => handleOpenChange(false), [handleOpenChange]);
	const title = current.kind === "connectors" ? "MCP connectors" : "Add";

	const renderBody = () => {
		if (current.kind === "root") {
			return (
				<>
					<button
						type="button"
						className={ROW}
						onClick={() => {
							onUploadFiles();
							close();
						}}
					>
						<Upload className="size-4 shrink-0 text-muted-foreground" />
						<span className="flex-1 text-left">Upload files</span>
					</button>
					<button type="button" className={ROW} onClick={() => push({ kind: "connectors" })}>
						<Unplug className="size-4 shrink-0 text-muted-foreground" />
						<span className="flex-1 text-left">MCP connectors</span>
						<ChevronRight className="size-4 shrink-0 text-muted-foreground" />
					</button>
				</>
			);
		}

		return (
			<>
				{connectorRows.length === 0 ? (
					<p className="px-4 py-6 text-center text-sm text-muted-foreground">{NO_MCP_SERVERS}</p>
				) : (
					connectorRows.map((row) => (
						<button
							type="button"
							key={row.type}
							className={ROW}
							onClick={() => {
								onSelectConnector(row);
								close();
							}}
						>
							{getConnectorIcon(row.type, "size-4 shrink-0 text-muted-foreground")}
							<span className="min-w-0 flex-1 truncate text-left">{row.title}</span>
							<ConnectorRowStatus row={row} className="text-xs" />
						</button>
					))
				)}
			</>
		);
	};

	return (
		<Drawer open={open} onOpenChange={handleOpenChange} shouldScaleBackground={false}>
			<DrawerTrigger asChild>{trigger}</DrawerTrigger>
			<DrawerContent className="h-[85vh] max-h-[85vh] z-80" overlayClassName="z-80">
				<DrawerHandle />
				<DrawerHeader className="flex flex-row items-center gap-1 px-2 pb-2 pt-1">
					{stack.length > 1 ? (
						<Button
							type="button"
							variant="ghost"
							size="icon"
							className="size-9 shrink-0"
							onClick={pop}
							aria-label="Back"
						>
							<ChevronLeft className="size-5" />
						</Button>
					) : (
						<span className="size-9 shrink-0" aria-hidden />
					)}
					<DrawerTitle className="flex-1 text-center text-base font-semibold">{title}</DrawerTitle>
					<span className="size-9 shrink-0" aria-hidden />
				</DrawerHeader>
				<div className="min-h-0 flex-1 overflow-y-auto scrollbar-thin pb-6">
					<div
						key={current.kind}
						className={cn(
							"animate-in fade-in-0 duration-200",
							dirRef.current === "forward" ? "slide-in-from-right-4" : "slide-in-from-left-4"
						)}
					>
						{renderBody()}
					</div>
				</div>
			</DrawerContent>
		</Drawer>
	);
}
