// Formatting helpers for the raw-event context cards (Device, App, OS, Runtime…).

// Keys whose numeric value is a byte count (memory_size, free_memory, app_memory,
// storage_size, …) — rendered human-readable.
const BYTE_KEY = /(memory|storage|ram|swap|heap)/i;
// Keys whose value is a timestamp (boot_time, app_start_time, …).
const TIME_KEY = /(time|_at|timestamp)$/i;

// Nicer titles for well-known context names; falls back to humanizeKey.
const CONTEXT_TITLES: Record<string, string> = {
	os: "Operating System",
	app: "App",
	device: "Device",
	runtime: "Runtime",
	browser: "Browser",
	gpu: "GPU",
	trace: "Trace",
	culture: "Culture",
};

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
