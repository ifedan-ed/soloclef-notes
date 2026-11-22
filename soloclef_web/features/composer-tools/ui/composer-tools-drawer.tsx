"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ReactNode, useCallback, useState } from "react";
import { Button } from "@/components/ui/button";
import {
	Drawer,
	DrawerContent,
	DrawerHandle,
	DrawerHeader,
	DrawerTitle,
	DrawerTrigger,
} from "@/components/ui/drawer";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { getToolDisplayName, getToolIcon } from "@/contracts/enums/toolIcons";
import { ConnectionIcon } from "../connection-icon";
import { CONNECTIONS_LABEL, menuGroupKey } from "../tool-menu-groups";
import type { ComposerTools } from "../use-composer-tools";

const ROW =
	"flex w-full items-center gap-3 px-4 py-3 text-sm transition-colors hover:bg-accent hover:text-accent-foreground";

/**
 * The tools control's list on a phone: one drawer of switches, where a
 * connection's row opens its own tools in place (with a back button)
 * rather than a second overlay.
 */
export function ComposerToolsDrawerBody({
	tools,
	openGroup,
	onOpenGroup,
}: {
	tools: ComposerTools;
	openGroup: string | null;
	onOpenGroup: (key: string) => void;
}) {
	const { menu, disabled, toggle, toggleGroup, loading } = tools;
	const toolRow = (name: string) => {
		const Icon = getToolIcon(name);
		return (
			<div key={name} className={ROW}>
				<Icon className="size-4 shrink-0 text-muted-foreground" />
				<span className="min-w-0 flex-1 truncate font-medium">{getToolDisplayName(name)}</span>
				<Switch
					checked={!disabled.has(name)}
					onCheckedChange={() => toggle(name)}
					aria-label={getToolDisplayName(name)}
					className="shrink-0"
				/>
			</div>
		);
	};
	const heading = (label: string) => (
		<div className="select-none px-4 pt-3 pb-1 font-semibold text-muted-foreground text-xs">
			{label}
		</div>
	);
	if (openGroup) {
		const group = menu.connections.find((g) => menuGroupKey(g) === openGroup);
		return <>{group?.tools.map((tool) => toolRow(tool.name))}</>;
	}
	if (loading) {
		return (
			<div className="px-4 pt-3 pb-2">
				<Skeleton className="mb-2 h-3 w-16" />
				{["t1", "t2", "t3", "t4"].map((k) => (
					<div key={k} className="flex items-center gap-3 py-2">
						<Skeleton className="size-4 shrink-0 rounded" />
						<Skeleton className="h-3.5 flex-1" />
						<Skeleton className="h-5 w-9 shrink-0 rounded-full" />
					</div>
				))}
			</div>
		);
	}
	return (
		<>
			{menu.own.map((group) => (
				<div key={group.label}>
					{heading(group.label)}
					{group.tools.map((tool) => toolRow(tool.name))}
				</div>
			))}
			{menu.connections.length > 0 ? (
				<div>
					{heading(CONNECTIONS_LABEL)}
					{menu.connections.map((group) => {
						const key = menuGroupKey(group);
						const names = group.tools.map((tool) => tool.name);
						return (
							<div key={key} className={ROW}>
								<button
									type="button"
									className="flex min-w-0 flex-1 items-center gap-3"
									onClick={() => onOpenGroup(key)}
								>
									<ConnectionIcon connector={group.connector} className="size-[18px]" />
									<span className="min-w-0 flex-1 truncate text-left font-medium">
										{group.label}
									</span>
									<ChevronRight className="size-4 shrink-0 text-muted-foreground" />
								</button>
								<Switch
									checked={!names.every((name) => disabled.has(name))}
									onCheckedChange={() => toggleGroup(names)}
									aria-label={group.label}
									className="shrink-0"
								/>
							</div>
						);
					})}
				</div>
			) : null}
			{menu.other ? (
				<div>
					{heading(menu.other.label)}
					{menu.other.tools.map((tool) => toolRow(tool.name))}
				</div>
			) : null}
		</>
	);
}

/** The tools control on a phone: the pill opens this drawer. */
export function ComposerToolsDrawer({
	tools,
	trigger,
}: {
	tools: ComposerTools;
	trigger: ReactNode;
}) {
	const t = useTranslations("composer_tools");
	const [open, setOpen] = useState(false);
	const [group, setGroup] = useState<string | null>(null);
	const handleOpenChange = useCallback((next: boolean) => {
		setOpen(next);
		// The next opening starts from the whole list.
		if (!next) setGroup(null);
	}, []);
	const opened = group ? tools.menu.connections.find((g) => menuGroupKey(g) === group) : undefined;
	return (
		<Drawer open={open} onOpenChange={handleOpenChange} shouldScaleBackground={false}>
			<DrawerTrigger asChild>{trigger}</DrawerTrigger>
			<DrawerContent className="z-80 h-[85vh] max-h-[85vh]" overlayClassName="z-80">
				<DrawerHandle />
				<DrawerHeader className="flex flex-row items-center gap-1 px-2 pt-1 pb-2">
					{group ? (
						<Button
							type="button"
							variant="ghost"
							size="icon"
							className="size-9 shrink-0"
							onClick={() => setGroup(null)}
							aria-label={t("back")}
						>
							<ChevronLeft className="size-5" />
						</Button>
					) : (
						<span className="size-9 shrink-0" aria-hidden />
					)}
					<DrawerTitle className="flex-1 text-center font-semibold text-base">
						{opened?.label ?? t("button")}
					</DrawerTitle>
					<span className="size-9 shrink-0" aria-hidden />
				</DrawerHeader>
				<div className="scrollbar-thin min-h-0 flex-1 overflow-y-auto pb-6">
					<ComposerToolsDrawerBody tools={tools} openGroup={group} onOpenGroup={setGroup} />
				</div>
			</DrawerContent>
		</Drawer>
	);
}
