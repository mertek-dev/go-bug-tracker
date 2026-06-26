import { useState } from "react";
import type { UptimeDay } from "#/lib/api";
import { cn } from "#/lib/cn";
import { uptimeBarColor } from "#/lib/monitorStatus";
import { m } from "#/translate/messages.js";

const DAY_LABEL: Record<string, () => string> = {
	up: () => m.monitor_operational(),
	degraded: () => m.monitor_degraded(),
	down: () => m.mon_status_down(),
	nodata: () => m.monitor_nodata(),
};

function fmtDate(d: string): string {
	// Parse at noon so local formatting doesn't shift the calendar day.
	return new Intl.DateTimeFormat(undefined, {
		month: "short",
		day: "numeric",
		year: "numeric",
	}).format(new Date(`${d}T12:00:00`));
}

// A status-page-style daily uptime bar chart (one bar per day, colored by
// status) with a hover tooltip showing that day's detail.
export function UptimeBars({ buckets }: { buckets: UptimeDay[] }) {
	const [hover, setHover] = useState<number | null>(null);
	const active = hover !== null ? buckets[hover] : null;

	return (
		<div className="relative">
			{/* biome-ignore lint/a11y/noStaticElementInteractions: clears the tooltip when the pointer leaves the strip; per-bar focus/hover drives it */}
			<div
				className="flex h-8 items-stretch gap-[2px]"
				onMouseLeave={() => setHover(null)}
			>
				{buckets.map((b, i) => (
					<button
						type="button"
						key={b.date}
						aria-label={b.date}
						onMouseEnter={() => setHover(i)}
						onFocus={() => setHover(i)}
						className={cn(
							"min-w-[2px] flex-1 cursor-default rounded-[1px] outline-none transition-opacity hover:opacity-80",
							uptimeBarColor(b.status),
							hover !== null && hover !== i && "opacity-60",
						)}
					/>
				))}
			</div>

			{active ? (
				// Anchor proportionally to the hovered bar's position so the tooltip
				// stays within the card at both ends (left edge → 0, right edge → full).
				<div
					className="pointer-events-none absolute bottom-full z-20 mb-2 w-max max-w-[16rem]"
					style={{
						left: `${(((hover ?? 0) + 0.5) / buckets.length) * 100}%`,
						transform: `translateX(-${(((hover ?? 0) + 0.5) / buckets.length) * 100}%)`,
					}}
				>
					<div className="rounded-md border border-border bg-surface px-2.5 py-1.5 text-xs shadow-lg">
						<div className="font-medium text-fg">{fmtDate(active.date)}</div>
						<div className="mt-0.5 flex items-center gap-1.5">
							<span
								className={cn(
									"size-2 shrink-0 rounded-[2px]",
									uptimeBarColor(active.status),
								)}
							/>
							<span className="text-muted">
								{(DAY_LABEL[active.status] ?? DAY_LABEL.nodata)()}
							</span>
						</div>
						{active.total > 0 ? (
							<div className="mt-0.5 text-muted">
								{m.monitor_uptime_pct_label({
									pct: active.uptime_pct.toFixed(1),
								})}{" "}
								· {m.monitor_bar_checks({ n: active.total })}
							</div>
						) : null}
					</div>
				</div>
			) : null}
		</div>
	);
}
