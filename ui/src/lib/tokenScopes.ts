import { m } from "#/translate/messages.js";

// Token permission scopes — mirrors internal/auth/scopes.go. The scope *string*
// (e.g. "event:read") is an API identifier shown verbatim (users need the exact
// value); only the human description is translated.
export type ScopeGroup = {
	heading: () => string;
	scopes: { value: string; desc: () => string }[];
};

export const SCOPE_GROUPS: ScopeGroup[] = [
	{
		heading: () => m.scope_group_events(),
		scopes: [
			{ value: "event:read", desc: () => m.scope_desc_event_read() },
			{ value: "event:write", desc: () => m.scope_desc_event_write() },
			{ value: "event:admin", desc: () => m.scope_desc_event_admin() },
		],
	},
	{
		heading: () => m.scope_group_projects(),
		scopes: [
			{ value: "project:read", desc: () => m.scope_desc_project_read() },
			{ value: "project:write", desc: () => m.scope_desc_project_write() },
			{ value: "project:admin", desc: () => m.scope_desc_project_admin() },
			{
				value: "project:releases",
				desc: () => m.scope_desc_project_releases(),
			},
		],
	},
	{
		heading: () => m.scope_group_org(),
		scopes: [
			{ value: "org:read", desc: () => m.scope_desc_org_read() },
			{ value: "org:write", desc: () => m.scope_desc_org_write() },
			{ value: "org:admin", desc: () => m.scope_desc_org_admin() },
		],
	},
];

/** A sensible default selection for a new token: read-only across domains. */
export const DEFAULT_SCOPES = ["event:read", "project:read"];
