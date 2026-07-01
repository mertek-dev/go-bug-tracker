import { Bar, BarChart, ReferenceLine, XAxis, YAxis } from "recharts";
import {
	ChartContainer,
	ChartTooltip,
	ChartTooltipContent,
	chartCursor,
} from "#/components/ui/chart";
import { formatBucketLabel } from "#/lib/format";
import { m } from "#/translate/messages.js";

export type Slot = { startMs: number; count: number };

/**
 * A bottom-aligned bar chart over fixed time slots (Recharts) with a per-bucket
 * hover tooltip (time + exact count). Shared by the issue-list Trend column and
 * the issue-detail volume + series charts.
 */
export function Bars({
	slots,
	daily,
	heightPx = 22,
	color = "var(--color-primary)",
	className,
	countLabel,
	axes = false,
	track = true,
}: {
	slots: Slot[];
	daily: boolean;
	heightPx?: number;
	// Bar fill (a CSS color / token var). Defaults to the accent token.
	color?: string;
	className?: string;
	// Tooltip count label; defaults to the event count. Override for other series.
	countLabel?: (n: number) => string;
	// Show labeled x (time) + y (count) axes — for the larger detail charts. The
	// dense list sparkline leaves this off.
	axes?: boolean;
	// Faint full-height track behind each bucket. Useful for sparse sparklines so
	// they read as a chart; larger charts with axes want just the bars.
	track?: boolean;
}) {
	const axisTick = {
		fontSize: 10,
		fill: "var(--color-muted-foreground)",
	} as const;
	// Floor the domain max at 1 so an all-zero series still has a valid (non-
	// degenerate) domain — otherwise Recharts renders nothing at all (not even
	// the background track), and the chart looks blank.
	const yDomain: [number, (max: number) => number] = [
		0,
		(max: number) => Math.max(max, 1),
	];
	return (
		<ChartContainer height={heightPx} className={className}>
			<BarChart
				accessibilityLayer
				data={slots}
				margin={{ top: 4, right: 0, bottom: 0, left: 0 }}
				barCategoryGap={1}
			>
				{axes ? (
					<XAxis
						dataKey="startMs"
						tickFormatter={(v) => formatBucketLabel(Number(v), daily)}
						tick={axisTick}
						tickLine={false}
						axisLine={{ stroke: "var(--color-border)" }}
						minTickGap={28}
						interval="preserveStartEnd"
						height={16}
					/>
				) : (
					<XAxis dataKey="startMs" hide />
				)}
				{axes ? (
					<YAxis
						width={26}
						tick={axisTick}
						tickLine={false}
						axisLine={false}
						allowDecimals={false}
						domain={yDomain}
					/>
				) : (
					<YAxis hide domain={yDomain} />
				)}
				<ChartTooltip
					cursor={chartCursor}
					content={
						<ChartTooltipContent
							hideSwatch
							labelFormatter={(label) =>
								formatBucketLabel(Number(label), daily)
							}
							valueFormatter={(v) => {
								const n = Number(v);
								if (countLabel) return countLabel(n);
								return n === 1
									? m.trend_event_one()
									: m.trend_events_other({ count: n });
							}}
						/>
					}
				/>
				{/* When axes are hidden (list sparkline), draw a baseline anyway so an
				    empty (no-data) chart still reads as a chart, not blank space. With
				    axes on, the XAxis line already provides it. */}
				{axes ? null : (
					<ReferenceLine y={0} stroke="var(--color-border)" strokeWidth={1} />
				)}
				<Bar
					dataKey="count"
					fill={color}
					fillOpacity={0.85}
					radius={[1, 1, 0, 0]}
					// Give real (non-zero) bars a visible minimum, but leave empty
					// buckets blank — otherwise every slot draws a 2px stub, which reads
					// as a baseline "line" at a different height in each series.
					minPointSize={(value) => ((value ?? 0) > 0 ? 2 : 0)}
					// A faint full-height track behind every bucket shows the chart's
					// extent + which time slots exist (so an empty/sparse series still
					// reads as a chart, not blank space). Larger charts (with axes) skip
					// it and show just the colored bars.
					background={
						track ? { fill: "var(--color-accent)", radius: 2 } : undefined
					}
					isAnimationActive={false}
				/>
			</BarChart>
		</ChartContainer>
	);
}
