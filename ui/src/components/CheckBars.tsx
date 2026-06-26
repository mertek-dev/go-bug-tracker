import { useMemo, useState } from "react";
import { cn } from "#/lib/cn";
import { checkBarColor, monitorStatusLabel } from "#/lib/monitorStatus";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

// One bar per check (uptime poll or cron check-in). Newest-first input; renders
// oldest→newest left→right, capped to the most recent `max` so a monitor with a
// huge history never floods the DOM. Hover shows that check's detail.
export interface CheckBarItem {
	id: string;
	status: string;
	at: string; // RFC3339
	detail: string;
}

export function CheckBars({
	checks,
	max = 90,
}: {
	checks: CheckBarItem[];
	max?: number;
}) {
	// Always render `max` slots (newest on the right); pad the left with empty
	// "no data" bars when there's less history, so the strip matches the
	// fixed-width status-page look.
	const shown = useMemo(() => {
		const recent = checks.slice(0, max).reverse();
		const pad = Math.max(0, max - recent.length);
		const empties: CheckBarItem[] = Array.from({ length: pad }, (_, i) => ({
			id: `pad-${i}`,
			status: "nodata",
			at: "",
			detail: "",
		}));
		return [...empties, ...recent];
	}, [checks, max]);
	const [hover, setHover] = useState<number | null>(null);
	const active = hover !== null ? shown[hover] : null;
	const frac = ((hover ?? 0) + 0.5) / Math.max(shown.length, 1);

	if (shown.length === 0) return null;

	return (
		<div className="relative">
			{/* biome-ignore lint/a11y/noStaticElementInteractions: clears the tooltip when the pointer leaves the strip; per-bar focus/hover drives it */}
			<div
				className="flex h-8 items-stretch gap-px"
				onMouseLeave={() => setHover(null)}
			>
				{shown.map((c, i) => (
					<button
						type="button"
						key={c.id}
						aria-label={c.at}
						onMouseEnter={() => setHover(i)}
						onFocus={() => setHover(i)}
						className={cn(
							"min-w-[2px] flex-1 cursor-default rounded-[1px] outline-none transition-opacity hover:opacity-80",
							checkBarColor(c.status),
							hover !== null && hover !== i && "opacity-60",
						)}
					/>
				))}
			</div>

			{active ? (
				<div
					className="pointer-events-none absolute bottom-full z-20 mb-2 w-max max-w-[18rem]"
					style={{
						left: `${frac * 100}%`,
						transform: `translateX(-${frac * 100}%)`,
					}}
				>
					<div className="rounded-md border border-border bg-surface px-2.5 py-1.5 text-xs shadow-lg">
						<div className="flex items-center gap-1.5">
							<span
								className={cn(
									"size-2 shrink-0 rounded-[2px]",
									checkBarColor(active.status),
								)}
							/>
							<span className="font-medium text-fg">
								{active.status === "nodata"
									? m.monitor_nodata()
									: monitorStatusLabel(active.status)}
							</span>
						</div>
						{active.at ? (
							<div className="mt-0.5 text-muted">{relativeTime(active.at)}</div>
						) : null}
						{active.detail ? (
							<div className="mt-0.5 truncate text-muted">{active.detail}</div>
						) : null}
					</div>
				</div>
			) : null}
		</div>
	);
}
