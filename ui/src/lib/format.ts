import { getLocale } from "#/translate/runtime.js";

const compactFormatters = new Map<string, Intl.NumberFormat>();

/** Compact number in the active locale: 20 → "20", 4123 → "4.1K", 1_200_000 → "1.2M". */
export function formatCompact(n: number): string {
	const locale = getLocale();
	let f = compactFormatters.get(locale);
	if (!f) {
		f = new Intl.NumberFormat(locale, {
			notation: "compact",
			maximumFractionDigits: 1,
		});
		compactFormatters.set(locale, f);
	}
	return f.format(n);
}

/** Human duration from milliseconds: 0.4 → "<1ms", 485 → "485ms", 1234 → "1.23s". */
export function formatDuration(ms: number): string {
	if (ms < 1) return "<1ms";
	if (ms < 1000) return `${Math.round(ms)}ms`;
	return `${(ms / 1000).toFixed(2)}s`;
}

/**
 * Label for a sparkline bucket's tooltip in the active locale. Daily buckets
 * show the date ("Jun 25"); hourly buckets add the hour ("Jun 25, 2 PM").
 */
export function formatBucketLabel(ms: number, daily: boolean): string {
	const opts: Intl.DateTimeFormatOptions = daily
		? { month: "short", day: "numeric" }
		: { month: "short", day: "numeric", hour: "numeric" };
	return new Intl.DateTimeFormat(getLocale(), opts).format(new Date(ms));
}
