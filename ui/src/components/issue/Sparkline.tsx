import { useMemo } from "react";
import type { Bucket } from "#/lib/api";
import { cn } from "#/lib/cn";

const HOUR_MS = 3_600_000;

/**
 * Volume sparkline: gap-fills sparse hourly buckets into a fixed `hours`-wide
 * bar chart ending at the current hour. Bar heights are normalized to the
 * busiest hour in the window.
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
	const slots = useMemo(() => {
		const nowHour = Math.floor(Date.now() / HOUR_MS) * HOUR_MS;
		const start = nowHour - (hours - 1) * HOUR_MS;
		const counts = new Array<number>(hours).fill(0);
		for (const b of buckets) {
			const ts = Math.floor(new Date(b.ts).getTime() / HOUR_MS) * HOUR_MS;
			const i = Math.round((ts - start) / HOUR_MS);
			if (i >= 0 && i < hours) counts[i] += b.count;
		}
		return counts;
	}, [buckets, hours]);

	const max = Math.max(1, ...slots);
	const total = slots.reduce((a, b) => a + b, 0);

	if (total === 0) return null;

	return (
		<div
			className={cn("flex h-8 items-end gap-px", className)}
			role="img"
			aria-label={`${total} events in the last ${hours}h`}
			title={`${total} events / ${hours}h`}
		>
			{slots.map((c, i) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: slots are fixed positional time buckets
					key={i}
					className="flex-1 rounded-sm bg-accent/70"
					style={{ height: `${Math.max(c > 0 ? 8 : 2, (c / max) * 100)}%` }}
				/>
			))}
		</div>
	);
}
