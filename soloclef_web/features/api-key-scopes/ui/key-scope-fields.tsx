"use client";

import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { accessOptions, groupsFor, type KeyAccess, type KeyTool } from "../lib/scopes";

interface KeyScopeFieldsProps {
	access: KeyAccess;
	onAccessChange: (access: KeyAccess) => void;
	chosen: ReadonlySet<KeyTool>;
	onChosenChange: (chosen: Set<KeyTool>) => void;
}

/**
 * The level of a new key and, below full access, a box per tool group. The
 * ticked groups are kept when the level changes, so moving from read and
 * write to read only and back does not lose them; the create sends only
 * those the level offers (scopeToSend).
 */
export function KeyScopeFields({
	access,
	onAccessChange,
	chosen,
	onChosenChange,
}: KeyScopeFieldsProps) {
	const groups = groupsFor(access);
	const toggle = (tool: KeyTool, on: boolean) => {
		const next = new Set(chosen);
		if (on) next.add(tool);
		else next.delete(tool);
		onChosenChange(next);
	};

	return (
		<div className="space-y-3">
			<div className="space-y-2">
				<Label>Access</Label>
				<SegmentedControl
					value={access}
					options={accessOptions}
					onValueChange={(value) => onAccessChange(value as KeyAccess)}
					ariaLabel="Access"
				/>
			</div>
			{groups.length > 0 && (
				<fieldset className="space-y-2" data-testid="key-tool-groups">
					<legend className="mb-2 text-sm font-medium">Tools</legend>
					{groups.map((group) => {
						const id = `key-tool-${group.tool}`;
						return (
							<div key={group.tool} className="flex items-center gap-2">
								{/* A stronger border than the shared box's, which is
								    barely visible unticked on the dark theme. */}
								<Checkbox
									id={id}
									className="border-muted-foreground/60"
									checked={chosen.has(group.tool)}
									onCheckedChange={(checked) => toggle(group.tool, checked === true)}
								/>
								<Label htmlFor={id} className="font-normal">
									{group.label}
								</Label>
							</div>
						);
					})}
				</fieldset>
			)}
		</div>
	);
}
