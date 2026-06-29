import { type MouseEvent, useState } from "react";
import { cn } from "#/lib/cn";
import { formatBucketLabel } from "#/lib/format";
import { m } from "#/translate/messages.js";

export type Slot = { startMs: number; count: number };

/**
 * A bottom-aligned bar chart over fixed time slots with a per-bucket hover
 * tooltip (time + exact count). Hovering is tracked on the container via the
 * cursor's x position, so the bars themselves stay presentational. Shared by
 * the issue-list Trend column and the issue-detail volume sparkline.
 */
export function Bars({
	slots,
	daily,
	heightPx = 22,
	barClassName = "bg-accent/60",
	className,
	countLabel,
}: {
	slots: Slot[];
	daily: boolean;
	heightPx?: number;
	barClassName?: string;
	className?: string;
	// Tooltip count label; defaults to the event count. Override for other series.
	countLabel?: (n: number) => string;
}) {
	const [hover, setHover] = useState<number | null>(null);
	const max = Math.max(1, ...slots.map((s) => s.count));
	const total = slots.reduce((a, s) => a + s.count, 0);

	function onMove(e: MouseEvent<HTMLDivElement>) {
		const rect = e.currentTarget.getBoundingClientRect();
		const i = Math.floor(((e.clientX - rect.left) / rect.width) * slots.length);
		setHover(Math.min(slots.length - 1, Math.max(0, i)));
	}

	return (
		<div
			className={cn("relative flex items-end gap-px", className)}
			style={{ height: heightPx }}
			role="img"
			aria-label={`${total} events`}
			onMouseMove={onMove}
			onMouseLeave={() => setHover(null)}
		>
			{slots.map((s, i) => (
				<span
					// biome-ignore lint/suspicious/noArrayIndexKey: fixed positional time buckets
					key={i}
					className={cn(
						"flex-1 rounded-[1px]",
						barClassName,
						hover === i && "brightness-150",
					)}
					style={{
						height: `${Math.max(s.count > 0 ? 12 : 6, (s.count / max) * 100)}%`,
					}}
				/>
			))}
			{hover !== null && slots[hover] ? (
				<div
					className="pointer-events-none absolute z-40 -translate-x-1/2 whitespace-nowrap rounded-md border border-border bg-surface px-2 py-1 text-[10px] leading-tight shadow-lg"
					style={{
						left: `${((hover + 0.5) / slots.length) * 100}%`,
						bottom: heightPx + 6,
					}}
				>
					<div className="text-muted">
						{formatBucketLabel(slots[hover].startMs, daily)}
					</div>
					<div className="font-medium text-fg">
						{countLabel
							? countLabel(slots[hover].count)
							: slots[hover].count === 1
								? m.trend_event_one()
								: m.trend_events_other({ count: slots[hover].count })}
					</div>
				</div>
			) : null}
		</div>
	);
}
