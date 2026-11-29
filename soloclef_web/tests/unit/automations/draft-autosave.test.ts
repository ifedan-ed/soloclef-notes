import assert from "node:assert/strict";
import test from "node:test";

import type { AutomationCreateRequest } from "@/contracts/types/automation.types";
import { automationDraft } from "@/contracts/types/automation-draft.types";
import { requestToKeep, stableJson } from "@/lib/automations/draft-autosave";
import { draftFields, requestWithFields } from "@/lib/automations/draft-fields";

/** A request as stored and read back (jsonb returns its keys in its own order). */
function stored(): AutomationCreateRequest {
	return {
		triggers: [
			{
				type: "schedule",
				params: { timezone: "Africa/Lagos", cron: "0 8 * * 1" },
				enabled: true,
				static_inputs: {},
			},
		],
		name: "Asthma papers",
		description: null,
		definition: {
			plan: [
				{
					step_id: "task",
					params: { query: "Summarise new asthma papers.", auto_approve_all: true },
					action: "agent_task",
				},
			],
			name: "Asthma papers",
			schema_version: "1.0",
			execution: { email_result: true },
			triggers: [],
		},
	} as unknown as AutomationCreateRequest;
}

test("requests compare by content, not by the order of their keys", () => {
	assert.equal(
		stableJson({ b: 1, a: { d: [1, { f: 2, e: 3 }], c: null } }),
		'{"a":{"c":null,"d":[1,{"e":3,"f":2}]},"b":1}'
	);
	assert.equal(stableJson({ a: undefined, b: 2 }), '{"b":2}');
});

test("an opened card keeps nothing: the draft is rewritten only by a change", () => {
	const request = stored();
	const fields = draftFields(request);
	assert.ok(fields);
	const unchanged = requestWithFields(request, fields);
	// Untouched, even if writing the fields back differs in form, nothing is kept:
	// a save would put the chat's version of the draft out of date for nothing.
	assert.equal(requestToKeep(request, unchanged, false, []), null);
	// Touched but back to what the draft holds: nothing to keep either.
	assert.equal(requestToKeep(request, unchanged, true, []), null);
	const renamed = requestWithFields(request, { ...fields, name: "Asthma, Thursdays" });
	assert.equal(requestToKeep(request, renamed, true, []), renamed);
	// What the card itself would not send is not kept.
	assert.equal(requestToKeep(request, renamed, true, ["Give the automation a name."]), null);
	assert.equal(requestToKeep(request, null, true, []), null);
});

test("the draft's version is read, and a server without one is still read", () => {
	const view = {
		id: "0b5c2f7e-1d2a-4c3b-9e8f-7a6b5c4d3e2f",
		status: "pending",
		request: stored(),
		automation_id: null,
		replaced_by: null,
		automation: null,
		folders: [],
		created_at: "2026-11-24T08:00:00Z",
	};
	assert.equal(automationDraft.parse(view).version, undefined);
	assert.equal(automationDraft.parse({ ...view, version: "ab12" }).version, "ab12");
});
