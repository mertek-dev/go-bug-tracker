import { m } from "#/translate/messages.js";
import { getLocale } from "#/translate/runtime.js";

const formatters = new Map<string, Intl.RelativeTimeFormat>();

function formatter(): Intl.RelativeTimeFormat {
	const locale = getLocale();
	let f = formatters.get(locale);
	if (!f) {
		f = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
		formatters.set(locale, f);
	}
	return f;
}

/** Compact relative time in the active locale, e.g. "3 minutes ago" / "3 phút trước". */
export function relativeTime(iso: string): string {
	const rtf = formatter();
	const sec = Math.round((new Date(iso).getTime() - Date.now()) / 1000);
	const abs = Math.abs(sec);
	if (abs < 60) return rtf.format(sec, "second");
	const min = Math.round(sec / 60);
	if (Math.abs(min) < 60) return rtf.format(min, "minute");
	const hr = Math.round(min / 60);
	if (Math.abs(hr) < 24) return rtf.format(hr, "hour");
	const day = Math.round(hr / 24);
	if (Math.abs(day) < 30) return rtf.format(day, "day");
	const mon = Math.round(day / 30);
	if (Math.abs(mon) < 12) return rtf.format(mon, "month");
	return rtf.format(Math.round(mon / 12), "year");
}

/**
 * Ultra-compact age since a past time, for the dense issue-list "Age" column:
 * "now", "49min", "3hr", "5d", "3mo", "1yr" (localized via message bundle).
 */
export function shortAge(iso: string): string {
	const sec = Math.max(
		0,
		Math.round((Date.now() - new Date(iso).getTime()) / 1000),
	);
	if (sec < 60) return m.age_now();
	const min = Math.floor(sec / 60);
	if (min < 60) return m.age_minutes({ n: min });
	const hr = Math.floor(min / 60);
	if (hr < 24) return m.age_hours({ n: hr });
	const day = Math.floor(hr / 24);
	if (day < 30) return m.age_days({ n: day });
	const mon = Math.floor(day / 30);
	if (mon < 12) return m.age_months({ n: mon });
	return m.age_years({ n: Math.floor(mon / 12) });
}
