const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

/** Compact, locale-aware relative time, e.g. "3 minutes ago". */
export function relativeTime(iso: string): string {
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
