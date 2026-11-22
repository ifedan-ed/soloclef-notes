"use client";

import { useAtomValue, useSetAtom } from "jotai";
import { useCallback, useEffect, useMemo } from "react";
import {
	agentToolsAtom,
	disabledToolsAtom,
	hydrateDisabledToolsAtom,
	toggleToolAtom,
} from "@/atoms/agent-tools/agent-tools.atoms";
import { groupMenuTools, type ToolMenu } from "./tool-menu-groups";

/** What the composer's tools control reads and changes. */
export interface ComposerTools {
	menu: ToolMenu;
	/** The tools switched off: every other listed tool is the assistant's. */
	disabled: ReadonlySet<string>;
	toggle: (name: string) => void;
	/** Switch a connection's tools on together, or off together. */
	toggleGroup: (names: string[]) => void;
	loading: boolean;
}

/**
 * The account's tools (GET /api/v1/agent/tools) and the switches kept in
 * this browser (agent-tools.atoms.ts). The choice is made once and kept:
 * every message carries it as `disabled_tools`, and the assistant decides
 * which of the tools left on a question needs.
 */
export function useComposerTools(): ComposerTools {
	const { data: tools } = useAtomValue(agentToolsAtom);
	const disabledList = useAtomValue(disabledToolsAtom);
	const setDisabled = useSetAtom(disabledToolsAtom);
	const toggle = useSetAtom(toggleToolAtom);
	const hydrate = useSetAtom(hydrateDisabledToolsAtom);
	// localStorage cannot be read while rendering on the server.
	useEffect(() => {
		hydrate();
	}, [hydrate]);
	const disabled = useMemo(() => new Set(disabledList), [disabledList]);
	const toggleGroup = useCallback(
		(names: string[]) => {
			if (names.every((name) => disabled.has(name))) {
				setDisabled((prev) => prev.filter((name) => !names.includes(name)));
			} else {
				setDisabled((prev) => [...new Set([...prev, ...names])]);
			}
		},
		[disabled, setDisabled]
	);
	const menu = useMemo(() => groupMenuTools(tools ?? []), [tools]);
	return { menu, disabled, toggle, toggleGroup, loading: !tools?.length };
}
