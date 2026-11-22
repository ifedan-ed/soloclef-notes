"use client";

import { Wrench } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ComponentProps, useState } from "react";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuPortal,
	DropdownMenuSub,
	DropdownMenuSubContent,
	DropdownMenuSubTrigger,
	DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { getToolDisplayName, getToolIcon } from "@/contracts/enums/toolIcons";
import { cn } from "@/lib/utils";
import { ConnectionIcon } from "../connection-icon";
import { CONNECTIONS_LABEL, menuGroupKey, type ToolMenu } from "../tool-menu-groups";
import { useComposerTools } from "../use-composer-tools";
import { ComposerToolsDrawer } from "./composer-tools-drawer";

const ITEM = "mb-1 last:mb-0 transition-all hover:bg-accent hover:text-accent-foreground";

type ComposerToolsMenuItemsProps = {
	menu: ToolMenu;
	disabled: ReadonlySet<string>;
	onToggle: (name: string) => void;
	onToggleGroup: (names: string[]) => void;
	loading: boolean;
};

/**
 * The tools as switches, grouped as the menu groups them: the chat's own
 * tools one row each, then each connection as one row whose switch covers
 * all its tools and whose submenu lists them. Must sit inside a
 * DropdownMenu.
 */
export function ComposerToolsMenuItems({
	menu,
	disabled,
	onToggle,
	onToggleGroup,
	loading,
}: ComposerToolsMenuItemsProps) {
	const [openGroup, setOpenGroup] = useState<string | null>(null);
	if (loading) {
		return (
			<div className="px-2 pt-1.5 pb-1">
				<Skeleton className="mb-1.5 h-2 w-12" />
				{["t1", "t2", "t3", "t4"].map((k) => (
					<div key={k} className="flex items-center gap-2 py-1">
						<Skeleton className="h-4 w-4 shrink-0 rounded" />
						<Skeleton className="h-3 flex-1" />
						<Skeleton className="h-4 w-8 shrink-0 rounded-full" />
					</div>
				))}
			</div>
		);
	}
	const toolRow = (name: string, withIcon: boolean) => {
		const on = !disabled.has(name);
		const Icon = getToolIcon(name);
		return (
			<DropdownMenuItem
				key={name}
				// A switch read as one: its state is the item's own.
				role="menuitemcheckbox"
				aria-checked={on}
				// Kept open: several switches are set in one visit.
				onSelect={(event) => {
					event.preventDefault();
					onToggle(name);
				}}
				className={cn(ITEM, on && "text-primary")}
			>
				{withIcon ? <Icon className="h-4 w-4" /> : null}
				<span className="min-w-0 flex-1 truncate">{getToolDisplayName(name)}</span>
				<Switch
					checked={on}
					tabIndex={-1}
					aria-hidden
					className="pointer-events-none shrink-0 origin-right scale-[0.6]"
				/>
			</DropdownMenuItem>
		);
	};
	const heading = (label: string) => (
		<DropdownMenuLabel className="px-2 pt-1.5 pb-0.5 font-semibold text-muted-foreground text-xs">
			{label}
		</DropdownMenuLabel>
	);
	return (
		<>
			{menu.own.map((group) => (
				<div key={group.label}>
					{heading(group.label)}
					{group.tools.map((tool) => toolRow(tool.name, true))}
				</div>
			))}
			{menu.connections.length > 0 ? (
				<div>
					{heading(CONNECTIONS_LABEL)}
					{menu.connections.map((group) => {
						const key = menuGroupKey(group);
						const names = group.tools.map((tool) => tool.name);
						const on = !names.every((name) => disabled.has(name));
						return (
							<DropdownMenuSub
								key={key}
								open={openGroup === key}
								onOpenChange={(open) => setOpenGroup(open ? key : null)}
							>
								<DropdownMenuSubTrigger
									className={cn(ITEM, "gap-1 [&>svg:last-child]:ml-0", on && "text-primary")}
								>
									<ConnectionIcon connector={group.connector} />
									<span className="min-w-0 flex-1 truncate">{group.label}</span>
									<Switch
										checked={on}
										tabIndex={-1}
										aria-label={group.label}
										onPointerDown={(event) => event.stopPropagation()}
										onClick={(event) => event.stopPropagation()}
										onCheckedChange={() => onToggleGroup(names)}
										className="mr-2 shrink-0 origin-right scale-[0.6]"
									/>
								</DropdownMenuSubTrigger>
								<DropdownMenuPortal>
									<DropdownMenuSubContent
										collisionPadding={8}
										className="max-h-56 w-60 overflow-y-auto overscroll-none"
									>
										{group.tools.map((tool) => toolRow(tool.name, false))}
									</DropdownMenuSubContent>
								</DropdownMenuPortal>
							</DropdownMenuSub>
						);
					})}
				</div>
			) : null}
			{menu.other ? (
				<div>
					{heading(menu.other.label)}
					{menu.other.tools.map((tool) => toolRow(tool.name, true))}
				</div>
			) : null}
		</>
	);
}

/** The pill's face: a tools mark, and the word where there is room. */
export function ComposerToolsButton({
	compact,
	className,
	...props
}: { compact: boolean } & ComponentProps<"button">) {
	const t = useTranslations("composer_tools");
	return (
		<button
			type="button"
			aria-label={t("button_aria")}
			{...props}
			className={cn(
				"inline-flex h-9 shrink-0 items-center justify-center gap-1.5 rounded-full border border-primary/10 bg-secondary/50 font-medium text-muted-foreground text-xs outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 data-[state=open]:text-foreground",
				compact ? "w-9" : "px-3",
				className
			)}
		>
			<Wrench className="size-3.5" aria-hidden />
			{compact ? null : t("button")}
		</button>
	);
}

/**
 * The composer's one tools control: which tools the assistant may use,
 * chosen once and kept for every message (in this browser), several at a
 * time. A dropdown where there is room, a drawer on a phone.
 */
export function ComposerToolsMenu({ compact = false }: { compact?: boolean }) {
	const tools = useComposerTools();
	if (compact) {
		return <ComposerToolsDrawer tools={tools} trigger={<ComposerToolsButton compact />} />;
	}
	return (
		<DropdownMenu>
			<DropdownMenuTrigger asChild>
				<ComposerToolsButton compact={false} />
			</DropdownMenuTrigger>
			<DropdownMenuContent
				className="max-h-[min(28rem,var(--radix-dropdown-menu-content-available-height))] w-72 overflow-y-auto overscroll-none"
				side="bottom"
				align="start"
				sideOffset={8}
				onCloseAutoFocus={(event) => event.preventDefault()}
			>
				<ComposerToolsMenuItems
					menu={tools.menu}
					disabled={tools.disabled}
					onToggle={tools.toggle}
					onToggleGroup={tools.toggleGroup}
					loading={tools.loading}
				/>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
