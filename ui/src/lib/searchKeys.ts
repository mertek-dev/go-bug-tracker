// The issue-search filter catalog powering the query input's autosuggest.
// Mirrors Sentry's filter keys (minus AI/Seer-specific ones, which are out of
// scope). Keys are literal query syntax (not translated); `group` is an id
// resolved to a localized label in the UI. `values` are known completions for
// enum-like keys (selecting one commits a `key:value` token).

export type SearchGroup =
	| "issue"
	| "event"
	| "error"
	| "release"
	| "user"
	| "http"
	| "device"
	| "os"
	| "geo"
	| "stack"
	| "sdk"
	| "trace"
	| "tag"; // custom project tags discovered from real data (not in the static catalog)

export interface SearchKey {
	key: string;
	group: SearchGroup;
	values?: string[];
}

const BOOL = ["true", "false"];
// Relative-date templates (`-` = within the last, `+`/`>` = older than).
const DATE = ["-1h", "-24h", "-7d", "-14d", "-30d", ">24h", "<24h", "+7d"];
// Numeric comparison templates.
const NUM = [">10", ">100", ">=5", "<10"];

export const SEARCH_KEYS: SearchKey[] = [
	// Issue
	{
		key: "is",
		group: "issue",
		values: [
			"unresolved",
			"resolved",
			"archived",
			"ignored",
			"muted",
			"new",
			"ongoing",
			"escalating",
			"regressed",
			"assigned",
			"unassigned",
		],
	},
	{
		key: "level",
		group: "issue",
		values: ["fatal", "error", "warning", "info", "debug"],
	},
	{ key: "issue.priority", group: "issue", values: ["high", "medium", "low"] },
	{ key: "assigned", group: "issue", values: ["me", "none"] },
	{ key: "assigned_or_suggested", group: "issue" },
	{ key: "bookmarks", group: "issue" },
	{ key: "has", group: "issue" },
	{ key: "issue", group: "issue" },
	{ key: "issue.category", group: "issue" },
	{ key: "issue.type", group: "issue" },
	{ key: "title", group: "issue" },
	{ key: "message", group: "issue" },
	{ key: "location", group: "issue" },
	{ key: "timesSeen", group: "issue", values: NUM },
	{ key: "userCount", group: "issue", values: NUM },
	{ key: "age", group: "issue", values: DATE },
	{ key: "firstSeen", group: "issue", values: DATE },
	{ key: "lastSeen", group: "issue", values: DATE },

	// Event
	{
		key: "event.type",
		group: "event",
		values: ["error", "transaction", "default", "csp"],
	},
	{ key: "event.timestamp", group: "event", values: DATE },
	{ key: "timestamp", group: "event", values: DATE },
	{ key: "id", group: "event" },
	{ key: "platform.name", group: "event" },
	{ key: "transaction", group: "event" },
	{ key: "dist", group: "event" },
	{ key: "environment", group: "event" },
	{ key: "server_name", group: "event" },
	{ key: "symbolicated_in_app", group: "event", values: BOOL },

	// Error
	{ key: "error.handled", group: "error", values: BOOL },
	{ key: "error.unhandled", group: "error", values: BOOL },
	{ key: "error.main_thread", group: "error", values: BOOL },
	{ key: "error.mechanism", group: "error" },
	{ key: "error.type", group: "error" },
	{ key: "error.value", group: "error" },
	{ key: "handled", group: "error", values: BOOL },
	{ key: "mechanism", group: "error" },

	// Release
	{ key: "release", group: "release" },
	{ key: "release.build", group: "release" },
	{ key: "release.package", group: "release" },
	{
		key: "release.stage",
		group: "release",
		values: ["adopted", "low_adoption", "replaced"],
	},
	{ key: "release.version", group: "release" },
	{ key: "firstRelease", group: "release" },

	// User
	{ key: "user.email", group: "user" },
	{ key: "user.id", group: "user" },
	{ key: "user.ip", group: "user" },
	{ key: "user.username", group: "user" },

	// HTTP
	{
		key: "http.method",
		group: "http",
		values: ["GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"],
	},
	{ key: "http.referer", group: "http" },
	{ key: "http.status_code", group: "http" },
	{ key: "http.url", group: "http" },
	{ key: "url", group: "http" },
	{ key: "domain", group: "http" },

	// Device
	{ key: "device.arch", group: "device" },
	{ key: "device.brand", group: "device" },
	{ key: "device.class", group: "device" },
	{ key: "device.family", group: "device" },
	{ key: "device.locale", group: "device" },
	{ key: "device.model_id", group: "device" },
	{ key: "device.name", group: "device" },
	{
		key: "device.orientation",
		group: "device",
		values: ["portrait", "landscape"],
	},
	{ key: "device.uuid", group: "device" },
	{ key: "app.in_foreground", group: "device", values: BOOL },

	// OS / runtime
	{ key: "os", group: "os" },
	{ key: "os.name", group: "os" },
	{ key: "os.build", group: "os" },
	{ key: "os.distribution_name", group: "os" },
	{ key: "os.distribution_version", group: "os" },
	{ key: "os.kernel_version", group: "os" },
	{ key: "runtime", group: "os" },
	{ key: "runtime.name", group: "os" },

	// Geo
	{ key: "geo.city", group: "geo" },
	{ key: "geo.country_code", group: "geo" },
	{ key: "geo.region", group: "geo" },
	{ key: "geo.subdivision", group: "geo" },

	// Stack trace
	{ key: "stack.abs_path", group: "stack" },
	{ key: "stack.filename", group: "stack" },
	{ key: "stack.function", group: "stack" },
	{ key: "stack.module", group: "stack" },
	{ key: "stack.package", group: "stack" },
	{ key: "stack.stack_level", group: "stack" },
	{ key: "interface_type", group: "stack" },

	// SDK
	{ key: "sdk.name", group: "sdk" },
	{ key: "sdk.version", group: "sdk" },

	// Trace
	{ key: "trace", group: "trace" },
];

export function findSearchKey(key: string): SearchKey | undefined {
	const k = key.toLowerCase();
	return SEARCH_KEYS.find((s) => s.key.toLowerCase() === k);
}

// Structural / numeric / date keys that are NOT backed by tag values, so the
// query input shouldn't fetch dynamic value completions for them.
const NON_DATA_KEYS = new Set([
	"is",
	"assigned",
	"assigned_or_suggested",
	"bookmarks",
	"has",
	"issue",
	"issue.category",
	"issue.type",
	"timesSeen",
	"userCount",
	"age",
	"firstSeen",
	"lastSeen",
	"timestamp",
	"event.timestamp",
	"id",
]);

// isDataKey reports whether `key:` values can be completed from real tag data
// (via GET /projects/:id/tags/:key/values).
export function isDataKey(key: string): boolean {
	return key !== "" && !NON_DATA_KEYS.has(key);
}
