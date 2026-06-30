import { useMemo } from "react";
import { Bar, BarChart, Cell, XAxis, YAxis } from "recharts";
import {
	ChartContainer,
	ChartTooltip,
	ChartTooltipContent,
	chartCursor,
} from "#/components/ui/chart";
import { checkFill, monitorStatusLabel } from "#/lib/monitorStatus";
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

	if (shown.length === 0) return null;

	return (
		<ChartContainer height={32}>
			<BarChart
				accessibilityLayer
				data={shown}
				margin={{ top: 0, right: 0, bottom: 0, left: 0 }}
				barCategoryGap={1}
			>
				<XAxis dataKey="id" hide />
				<YAxis hide domain={[0, 1]} />
				<ChartTooltip
					cursor={chartCursor}
					content={
						<ChartTooltipContent
							valueFormatter={(_v, entry) => {
								const c = entry.payload as unknown as CheckBarItem;
								const label =
									c.status === "nodata"
										? m.monitor_nodata()
										: monitorStatusLabel(c.status);
								const when = c.at ? ` · ${relativeTime(c.at)}` : "";
								const detail = c.detail ? ` · ${c.detail}` : "";
								return `${label}${when}${detail}`;
							}}
						/>
					}
				/>
				{/* All bars full height; status drives the color. */}
				<Bar dataKey={() => 1} radius={[1, 1, 1, 1]} isAnimationActive={false}>
					{shown.map((c) => (
						<Cell key={c.id} fill={checkFill(c.status)} />
					))}
				</Bar>
			</BarChart>
		</ChartContainer>
	);
}
