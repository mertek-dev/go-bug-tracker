import { Bar, BarChart, Cell, XAxis, YAxis } from "recharts";
import {
	ChartContainer,
	ChartTooltip,
	ChartTooltipContent,
	chartCursor,
} from "#/components/ui/chart";
import type { UptimeDay } from "#/lib/api";
import { uptimeFill } from "#/lib/monitorStatus";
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

// A status-page-style daily uptime bar chart (Recharts): one full-height bar per
// day, colored by status, with a hover tooltip showing that day's detail.
export function UptimeBars({ buckets }: { buckets: UptimeDay[] }) {
	return (
		<ChartContainer height={32}>
			<BarChart
				accessibilityLayer
				data={buckets}
				margin={{ top: 0, right: 0, bottom: 0, left: 0 }}
				barCategoryGap={2}
			>
				<XAxis dataKey="date" hide />
				<YAxis hide domain={[0, 1]} />
				<ChartTooltip
					cursor={chartCursor}
					content={
						<ChartTooltipContent
							labelFormatter={(label) => fmtDate(String(label))}
							valueFormatter={(_v, entry) => {
								const d = entry.payload as unknown as UptimeDay;
								const label = (DAY_LABEL[d.status] ?? DAY_LABEL.nodata)();
								if (d.total <= 0) return label;
								return `${label} · ${m.monitor_uptime_pct_label({
									pct: d.uptime_pct.toFixed(1),
								})} · ${m.monitor_bar_checks({ n: d.total })}`;
							}}
						/>
					}
				/>
				{/* All bars full height; status drives the color. */}
				<Bar dataKey={() => 1} radius={[1, 1, 1, 1]} isAnimationActive={false}>
					{buckets.map((b) => (
						<Cell key={b.date} fill={uptimeFill(b.status)} />
					))}
				</Bar>
			</BarChart>
		</ChartContainer>
	);
}
