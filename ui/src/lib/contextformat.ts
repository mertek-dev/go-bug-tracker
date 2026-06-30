// Formatting helpers for the raw-event context cards (Device, App, OS, Runtime…).

// Keys whose numeric value is a byte count (memory_size, free_memory, app_memory,
// storage_size, …) — rendered human-readable.
const BYTE_KEY = /(memory|storage|ram|swap|heap)/i;
// Keys whose value is a timestamp (boot_time, app_start_time, …).
const TIME_KEY = /(time|_at|timestamp|^started$|^finished$)$/i;
// Keys whose numeric value is a duration in seconds (session duration, …).
const DURATION_KEY = /^(duration|elapsed)$/i;

// Nicer titles for well-known context names; falls back to humanizeKey.
const CONTEXT_TITLES: Record<string, string> = {
	os: "Operating System",
	app: "App",
	device: "Device",
	runtime: "Runtime",
	browser: "Browser",
	gpu: "GPU",
	trace: "Trace details",
	culture: "Culture",
	session: "Session",
	response: "Response",
	state: "State",
	profile: "Profile",
	cloud_resource: "Cloud resource",
};

// Display priority for context cards: the high-signal ones first, then the rest
// alphabetically. Lower index = earlier.
const CONTEXT_ORDER = [
	"trace",
	"session",
	"runtime",
	"browser",
	"os",
	"device",
	"app",
	"culture",
	"gpu",
	"response",
];

// orderContextEntries sorts [name, fields] context pairs by display priority so
// the most useful cards (trace details, session, runtime…) lead.
export function orderContextEntries<T>(entries: [string, T][]): [string, T][] {
	const rank = (name: string) => {
		const i = CONTEXT_ORDER.indexOf(name.toLowerCase());
		return i === -1 ? CONTEXT_ORDER.length : i;
	};
	return [...entries].sort((a, b) => {
		const d = rank(a[0]) - rank(b[0]);
		return d !== 0 ? d : a[0].localeCompare(b[0]);
	});
}

/** Formats a duration in seconds as "1h 2m", "2m 3s", or "45s". */
function formatDuration(seconds: number): string {
	if (!Number.isFinite(seconds) || seconds < 0) return String(seconds);
	const s = Math.round(seconds);
	const h = Math.floor(s / 3600);
	const m = Math.floor((s % 3600) / 60);
	const sec = s % 60;
	if (h > 0) return `${h}h ${m}m`;
	if (m > 0) return `${m}m ${sec}s`;
	return `${sec}s`;
}

/** 1536 → "1.5 KB", 8589934592 → "8.0 GB". */
export function formatBytes(n: number): string {
	if (!Number.isFinite(n) || n < 0) return String(n);
	if (n === 0) return "0 B";
	const units = ["B", "KB", "MB", "GB", "TB", "PB"];
	const i = Math.min(
		units.length - 1,
		Math.floor(Math.log(n) / Math.log(1024)),
	);
	const v = n / 1024 ** i;
	return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

/** "app_memory" → "App Memory", "processor_count" → "Processor Count". */
export function humanizeKey(key: string): string {
	return key.replace(/[_-]+/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

/** Display title for a context block. */
export function contextTitle(name: string): string {
	return CONTEXT_TITLES[name.toLowerCase()] ?? humanizeKey(name);
}

/** Formats one context field value, keyed by its name so bytes/time/frequency render nicely. */
export function formatContextValue(key: string, value: unknown): string {
	if (value === null || value === undefined) return "—";
	if (typeof value === "boolean") return value ? "Yes" : "No";
	if (typeof value === "number") {
		if (BYTE_KEY.test(key)) return formatBytes(value);
		if (DURATION_KEY.test(key)) return formatDuration(value);
		if (/frequency/i.test(key)) return `${value.toLocaleString()} MHz`;
		return value.toLocaleString();
	}
	if (typeof value === "string") {
		if (BYTE_KEY.test(key) && /^\d+$/.test(value))
			return formatBytes(Number(value));
		if (TIME_KEY.test(key)) {
			const t = new Date(value);
			if (!Number.isNaN(t.getTime())) return t.toLocaleString();
		}
		return value;
	}
	return JSON.stringify(value);
}
