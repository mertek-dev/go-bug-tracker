import { useMemo } from "react";
import { Bars, type Slot } from "#/components/issue/Bars";
import type { Bucket } from "#/lib/api";
import { formatCompact } from "#/lib/format";
import { m } from "#/translate/messages.js";

const HOUR_MS = 3_600_000;
const DAY_MS = 86_400_000;

/**
 * List-view trend: a fixed-width bar chart over the selected window plus the
 * window total and a New/Ongoing label. Windows ≤ 48h render hourly bars; longer
 * windows render daily bars (so 14d shows ~14 bars, not 336). Each bar is
 * hoverable (time + count) via the shared Bars component.
 */
export function IssueTrend({
	buckets,
	windowHours,
	firstSeen,
}: {
	buckets: Bucket[];
	windowHours: number;
	firstSeen: string;
}) {
	const daily = windowHours > 48;
	const { slots, total } = useMemo(() => {
		const slotMs = daily ? DAY_MS : HOUR_MS;
		const bars = daily ? Math.round(windowHours / 24) : windowHours;
		const nowSlot = Math.floor(Date.now() / slotMs) * slotMs;
		const start = nowSlot - (bars - 1) * slotMs;
		const out: Slot[] = Array.from({ length: bars }, (_, i) => ({
			startMs: start + i * slotMs,
			count: 0,
		}));
		let sum = 0;
		for (const b of buckets) {
			const ts = Math.floor(new Date(b.ts).getTime() / slotMs) * slotMs;
			const i = Math.round((ts - start) / slotMs);
			if (i >= 0 && i < bars) {
				out[i].count += b.count;
				sum += b.count;
			}
		}
		return { slots: out, total: sum };
	}, [buckets, windowHours, daily]);

	const isNew =
		Date.now() - new Date(firstSeen).getTime() < windowHours * HOUR_MS;

	return (
		<div className="w-full">
			<div className="flex items-end gap-1">
				<Bars slots={slots} daily={daily} className="min-w-0 flex-1" />
				{total > 0 ? (
					<span className="text-[10px] text-muted-foreground tabular leading-none">
						{formatCompact(total)}
					</span>
				) : null}
			</div>
			<div
				className={`mt-0.5 text-[10px] uppercase tracking-wide ${
					isNew ? "text-primary" : "text-muted-foreground"
				}`}
			>
				{isNew ? m.issue_trend_new() : m.issue_trend_ongoing()}
			</div>
		</div>
	);
}
