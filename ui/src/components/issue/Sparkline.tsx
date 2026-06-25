import { useMemo } from "react";
import { Bars, type Slot } from "#/components/issue/Bars";
import type { Bucket } from "#/lib/api";

const HOUR_MS = 3_600_000;

/**
 * Volume sparkline: gap-fills sparse hourly buckets into a fixed `hours`-wide
 * bar chart ending at the current hour. Each bar is hoverable (hour + count)
 * via the shared Bars component.
 */
export function Sparkline({
	buckets,
	hours = 24,
	className,
}: {
	buckets: Bucket[];
	hours?: number;
	className?: string;
}) {
	const slots = useMemo<Slot[]>(() => {
		const nowHour = Math.floor(Date.now() / HOUR_MS) * HOUR_MS;
		const start = nowHour - (hours - 1) * HOUR_MS;
		const out: Slot[] = Array.from({ length: hours }, (_, i) => ({
			startMs: start + i * HOUR_MS,
			count: 0,
		}));
		for (const b of buckets) {
			const ts = Math.floor(new Date(b.ts).getTime() / HOUR_MS) * HOUR_MS;
			const i = Math.round((ts - start) / HOUR_MS);
			if (i >= 0 && i < hours) out[i].count += b.count;
		}
		return out;
	}, [buckets, hours]);

	const total = slots.reduce((a, s) => a + s.count, 0);
	if (total === 0) return null;

	return (
		<Bars
			slots={slots}
			daily={false}
			heightPx={32}
			barClassName="bg-accent/70"
			className={className}
		/>
	);
}
