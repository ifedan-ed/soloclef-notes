import {
	BadgeCheck,
	Brain,
	Calendar,
	CalendarCog,
	CalendarDays,
	CalendarPlus,
	CalendarSearch,
	CalendarX,
	Clapperboard,
	Contact,
	ExternalLink,
	FileInput,
	FileOutput,
	FilePenLine,
	FilePlus,
	Files,
	FileText,
	FileX,
	Film,
	FolderOpen,
	FolderPlus,
	FolderSearch,
	FolderTree,
	FolderX,
	ImageIcon,
	LibraryBig,
	ListTodo,
	type LucideIcon,
	Mic2,
	Notebook,
	NotebookPen,
	NotebookText,
	Route,
	ScanText,
	Search,
	SearchCode,
	SquareCode,
	SquareTerminal,
	Terminal,
	UserPen,
	UserPlus,
	Workflow,
	Wrench,
} from "lucide-react";
import { CONNECTOR_TOOL_ICON_PATHS } from "@/contracts/enums/toolIcons";
import type { ActivityData, ActivityStatus } from "@/lib/chat/activity-journal";

export function getActivityPresentation(
	activity: ActivityData,
	threadRunning: boolean
): { status: ActivityStatus; title: string } {
	const status = activity.status === "running" && !threadRunning ? "interrupted" : activity.status;
	return {
		status,
		title: status === "running" && activity.progressTitle ? activity.progressTitle : activity.title,
	};
}

const ACTIVITY_ICONS: Record<string, LucideIcon> = {
	"badge-check": BadgeCheck,
	brain: Brain,
	calendar: Calendar,
	"calendar-cog": CalendarCog,
	"calendar-days": CalendarDays,
	"calendar-plus": CalendarPlus,
	"calendar-search": CalendarSearch,
	"calendar-x": CalendarX,
	clapperboard: Clapperboard,
	contact: Contact,
	"external-link": ExternalLink,
	file: FileText,
	"file-input": FileInput,
	"file-output": FileOutput,
	"file-pen": FilePenLine,
	"file-plus": FilePlus,
	"file-text": FileText,
	"file-x": FileX,
	files: Files,
	film: Film,
	"folder-open": FolderOpen,
	"folder-plus": FolderPlus,
	"folder-search": FolderSearch,
	"folder-tree": FolderTree,
	"folder-x": FolderX,
	image: ImageIcon,
	library: LibraryBig,
	"list-todo": ListTodo,
	microphone: Mic2,
	notebook: Notebook,
	"notebook-pen": NotebookPen,
	"notebook-text": NotebookText,
	route: Route,
	"scan-text": ScanText,
	"search-code": SearchCode,
	search: Search,
	"square-code": SquareCode,
	"square-terminal": SquareTerminal,
	terminal: Terminal,
	tool: Wrench,
	"user-pen": UserPen,
	"user-plus": UserPlus,
	research: Search,
	artifact: FileOutput,
	connector: Workflow,
	action: Wrench,
	workflow: Workflow,
};

export function getActivityIcon(iconKey: string, category: ActivityData["category"]): LucideIcon {
	return ACTIVITY_ICONS[iconKey] ?? ACTIVITY_ICONS[category] ?? Wrench;
}

const SERVICE_LOGOS: Record<string, { src: string; alt: string }> = {
	exa: { src: "/connectors/exa.svg", alt: "Exa" },
	tavily: { src: "/connectors/tavily.svg", alt: "Tavily" },
	web: { src: "/connectors/web.svg", alt: "Web" },
};

export function getConnectorLogo(integration: ActivityData["integration"]) {
	if (integration?.key && CONNECTOR_TOOL_ICON_PATHS[integration.key]) {
		return CONNECTOR_TOOL_ICON_PATHS[integration.key];
	}
	if (integration?.key && SERVICE_LOGOS[integration.key]) return SERVICE_LOGOS[integration.key];
	if (integration?.source === "mcp") {
		return { src: "/connectors/modelcontextprotocol.svg", alt: "Connected app" };
	}
	return undefined;
}
