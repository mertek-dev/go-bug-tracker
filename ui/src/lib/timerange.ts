// A toolbar time filter is either a relative window ("last N minutes", 0 = all
// time) or an absolute epoch-ms range. The issue-list API takes absolute
// since/until ms, so a relative window is resolved against the current clock
// only at request time (see toRangeParams).

export type TimeRange =
	| { kind: "period"; minutes: number }
	| { kind: "absolute"; start: number; end: number };

export interface RelativePreset {
	/** i18n message key suffix, e.g. "1h" → m.period_1h. */
	key: "all" | "1h" | "24h" | "7d" | "14d" | "30d" | "90d";
	minutes: number;
}

const MIN = 1;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

export const RELATIVE_PRESETS: RelativePreset[] = [
	{ key: "all", minutes: 0 },
	{ key: "1h", minutes: HOUR },
	{ key: "24h", minutes: DAY },
	{ key: "7d", minutes: 7 * DAY },
	{ key: "14d", minutes: 14 * DAY },
	{ key: "30d", minutes: 30 * DAY },
	{ key: "90d", minutes: 90 * DAY },
];

export const DEFAULT_RANGE: TimeRange = { kind: "period", minutes: 14 * DAY };

// A stable string identity for a range, for use as an effect dependency (a
// relative window must NOT re-resolve against the clock on every render).
export function rangeKey(r: TimeRange): string {
	return r.kind === "period" ? `p:${r.minutes}` : `a:${r.start}-${r.end}`;
}

// Resolve to the absolute since/until ms the API expects. Relative windows are
// anchored to `now` here; "all time" sends nothing.
export function toRangeParams(
	r: TimeRange,
	now: number = Date.now(),
): { since?: number; until?: number } {
	if (r.kind === "absolute") return { since: r.start, until: r.end };
	if (r.minutes <= 0) return {};
	return { since: now - r.minutes * 60_000 };
}

// The relative minutes to persist with a saved search (0 for absolute ranges,
// which Sentry doesn't persist either).
export function rangeMinutes(r: TimeRange): number {
	return r.kind === "period" ? r.minutes : 0;
}
