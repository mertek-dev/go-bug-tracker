import { Link } from "@tanstack/react-router";
import { Bar, BarChart, Cell, XAxis, YAxis } from "recharts";
import { Bars } from "#/components/issue/Bars";
import {
	ChartContainer,
	ChartTooltip,
	ChartTooltipContent,
	chartCursor,
} from "#/components/ui/chart";
import type { Dashboard, DashboardCrashPoint, WidgetType } from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatBucketLabel, formatDuration } from "#/lib/format";
import { m } from "#/translate/messages.js";

// The metrics a KPI widget can show, and the widget kinds the "add" menu offers.
export type Metric =
	| "events"
	| "new_issues"
	| "unresolved_issues"
	| "crash_free_sessions"
	| "p95_ms"
	| "tpm"
	| "uptime_pct";

export const METRICS: Metric[] = [
	"events",
	"new_issues",
	"unresolved_issues",
	"crash_free_sessions",
	"p95_ms",
	"tpm",
	"uptime_pct",
];

export function metricLabel(metric: Metric): string {
	switch (metric) {
		case "events":
			return m.dashboard_kpi_events();
		case "new_issues":
			return m.dashboard_kpi_new_issues();
		case "unresolved_issues":
			return m.dashboard_kpi_unresolved();
		case "crash_free_sessions":
			return m.dashboard_kpi_crash_free();
		case "p95_ms":
			return m.dashboard_kpi_p95();
		case "tpm":
			return m.dashboard_kpi_throughput();
		case "uptime_pct":
			return m.dashboard_kpi_uptime();
	}
}

export function metricValue(data: Dashboard, metric: Metric): string {
	const s = data.summary;
	switch (metric) {
		case "events":
			return fmtInt(s.events);
		case "new_issues":
			return fmtInt(s.new_issues);
		case "unresolved_issues":
			return fmtInt(s.unresolved_issues);
		case "crash_free_sessions":
			return fmtPct(s.crash_free_sessions);
		case "p95_ms":
			return s.transactions > 0
				? formatDuration(s.p95_ms)
				: m.dashboard_no_data();
		case "tpm":
			return m.dashboard_tpm({ n: s.tpm.toFixed(2) });
		case "uptime_pct":
			return fmtPct(s.uptime_pct);
	}
}

export const ALL_WIDGET_TYPES: WidgetType[] = [
	"kpi",
	"event_volume",
	"crash_free",
	"top_issues",
	"top_txns",
	"projects",
];

export function widgetTypeLabel(t: WidgetType): string {
	switch (t) {
		case "kpi":
			return m.dashboard_widget_kpi();
		case "event_volume":
			return m.dashboard_volume_title();
		case "crash_free":
			return m.dashboard_crashfree_title();
		case "top_issues":
			return m.dashboard_top_issues();
		case "top_txns":
			return m.dashboard_top_txns();
		case "projects":
			return m.dashboard_per_project();
	}
}

// widgetTitle resolves a widget's heading: its custom title, else a sensible
// default for its type (the metric label for a KPI).
export function widgetTitle(
	type: WidgetType,
	config: Record<string, unknown>,
	custom: string,
): string {
	if (custom.trim()) return custom;
	if (type === "kpi") return metricLabel(readMetric(config));
	return widgetTypeLabel(type);
}

export function readMetric(config: Record<string, unknown>): Metric {
	const m = config?.metric;
	return METRICS.includes(m as Metric) ? (m as Metric) : "events";
}

function readLimit(config: Record<string, unknown>): number {
	const n = Number(config?.limit);
	return Number.isFinite(n) && n > 0 ? Math.min(n, 25) : 5;
}

// WidgetBody renders the inner content for a widget type from the shared
// Overview payload. The caller supplies the surrounding Card + heading.
export function WidgetBody({
	type,
	config = {},
	data,
}: {
	type: WidgetType;
	config?: Record<string, unknown>;
	data: Dashboard;
}) {
	switch (type) {
		case "kpi":
			return (
				<div className="font-semibold text-3xl tabular-nums">
					{metricValue(data, readMetric(config))}
				</div>
			);
		case "event_volume":
			return data.summary.events > 0 ? (
				<Bars
					slots={data.volume.map((v) => ({
						startMs: v.start_ms,
						count: v.count,
					}))}
					daily={data.granularity === "day"}
					heightPx={160}
					axes
					track={false}
				/>
			) : (
				<EmptyChart text={m.dashboard_empty_volume()} />
			);
		case "crash_free":
			return data.crash_free.some((c) => c.pct >= 0) ? (
				<CrashFreeBars
					points={data.crash_free}
					daily={data.granularity === "day"}
				/>
			) : (
				<EmptyChart text={m.dashboard_empty_crashfree()} />
			);
		case "top_issues":
			return <TopIssuesBody data={data} limit={readLimit(config)} />;
		case "top_txns":
			return <TopTxnsBody data={data} limit={readLimit(config)} />;
		case "projects":
			return <ProjectsBody data={data} />;
	}
}

function TopIssuesBody({ data, limit }: { data: Dashboard; limit: number }) {
	const items = data.top_issues.slice(0, limit);
	if (items.length === 0)
		return (
			<p className="text-muted-foreground text-sm">
				{m.dashboard_empty_issues()}
			</p>
		);
	return (
		<ul className="space-y-1.5">
			{items.map((i) => (
				<li key={i.id}>
					<Link
						to="/projects/$projectId/issues/$issueId"
						params={{ projectId: i.project_id, issueId: i.id }}
						className="flex items-center gap-2 rounded-md px-2 py-1 hover:bg-accent"
					>
						<span
							className={cn("size-2 shrink-0 rounded-full", levelDot(i.level))}
						/>
						<span className="min-w-0 flex-1 truncate text-sm">
							<span className="font-medium">{i.type || "Error"}</span>
							{i.value ? (
								<span className="text-muted-foreground"> {i.value}</span>
							) : null}
						</span>
						<span className="shrink-0 tabular-nums text-muted-foreground text-xs">
							{fmtInt(i.count)}
						</span>
					</Link>
				</li>
			))}
		</ul>
	);
}

function TopTxnsBody({ data, limit }: { data: Dashboard; limit: number }) {
	const items = data.top_txns.slice(0, limit);
	if (items.length === 0)
		return (
			<p className="text-muted-foreground text-sm">
				{m.dashboard_empty_txns()}
			</p>
		);
	return (
		<ul className="space-y-1.5">
			{items.map((t) => (
				<li
					key={`${t.project_id}:${t.transaction}`}
					className="flex items-center gap-2 px-2 py-1"
				>
					<span className="min-w-0 flex-1 truncate font-mono text-sm">
						{t.transaction}
					</span>
					<span className="shrink-0 tabular-nums font-medium text-sm">
						{formatDuration(t.p95)}
					</span>
				</li>
			))}
		</ul>
	);
}

function ProjectsBody({ data }: { data: Dashboard }) {
	const rows = data.projects ?? [];
	if (rows.length === 0)
		return (
			<p className="text-muted-foreground text-sm">
				{m.dashboard_empty_issues()}
			</p>
		);
	return (
		<div className="overflow-x-auto">
			<table className="w-full text-sm">
				<thead>
					<tr className="border-border border-b text-[11px] text-muted-foreground uppercase tracking-wide">
						<th className="px-2 py-1.5 text-left font-medium">
							{m.dashboard_col_project()}
						</th>
						<th className="px-2 py-1.5 text-right font-medium">
							{m.dashboard_col_events()}
						</th>
						<th className="px-2 py-1.5 text-right font-medium">
							{m.dashboard_col_unresolved()}
						</th>
						<th className="px-2 py-1.5 text-right font-medium">
							{m.dashboard_col_crashfree()}
						</th>
					</tr>
				</thead>
				<tbody>
					{rows.map((p) => (
						<tr
							key={p.project_id}
							className="border-border border-b last:border-b-0 hover:bg-accent/30"
						>
							<td className="px-2 py-1.5">
								<Link
									to="/projects/$projectId/dashboard"
									params={{ projectId: p.project_id }}
									className="truncate font-medium hover:text-primary"
								>
									{p.name || p.slug || p.project_id}
								</Link>
							</td>
							<td className="px-2 py-1.5 text-right tabular-nums text-muted-foreground">
								{fmtInt(p.events)}
							</td>
							<td className="px-2 py-1.5 text-right tabular-nums text-muted-foreground">
								{fmtInt(p.unresolved_issues)}
							</td>
							<td className="px-2 py-1.5 text-right tabular-nums text-muted-foreground">
								{fmtPct(p.crash_free_sessions)}
							</td>
						</tr>
					))}
				</tbody>
			</table>
		</div>
	);
}

export function EmptyChart({ text }: { text: string }) {
	return (
		<div className="grid h-[120px] place-items-center text-muted-foreground text-sm">
			{text}
		</div>
	);
}

// A bar strip for the crash-free-sessions series (Recharts). Bar height maps to
// the percentage; per-bar color is the health threshold. Hover shows date +
// pct + session count.
export function CrashFreeBars({
	points,
	daily,
}: {
	points: DashboardCrashPoint[];
	daily: boolean;
}) {
	const axisTick = {
		fontSize: 10,
		fill: "var(--color-muted-foreground)",
	} as const;
	return (
		<ChartContainer height={160}>
			<BarChart
				accessibilityLayer
				data={points}
				margin={{ top: 4, right: 0, bottom: 0, left: 0 }}
				barCategoryGap={1}
			>
				<XAxis
					dataKey="start_ms"
					tickFormatter={(v) => formatBucketLabel(Number(v), daily)}
					tick={axisTick}
					tickLine={false}
					axisLine={{ stroke: "var(--color-border)" }}
					minTickGap={28}
					interval="preserveStartEnd"
					height={16}
				/>
				<YAxis
					width={38}
					domain={[0, 100]}
					ticks={[0, 50, 100]}
					tickFormatter={(v) => `${v}%`}
					tick={axisTick}
					tickLine={false}
					axisLine={false}
				/>
				<ChartTooltip
					cursor={chartCursor}
					content={
						<ChartTooltipContent
							hideSwatch
							labelFormatter={(label) =>
								formatBucketLabel(Number(label), daily)
							}
							valueFormatter={(_v, entry) => {
								const p = entry.payload as unknown as DashboardCrashPoint;
								if (p.pct < 0) return m.dashboard_no_data();
								const sessions =
									p.sessions > 0 ? ` · ${p.sessions.toLocaleString()}` : "";
								return `${p.pct.toFixed(1)}%${sessions}`;
							}}
						/>
					}
				/>
				{/* pct<0 means "no data": clamp to 0 so no bar renders. */}
				<Bar
					dataKey={(p: DashboardCrashPoint) => Math.max(0, p.pct)}
					radius={[1, 1, 0, 0]}
					minPointSize={2}
					isAnimationActive={false}
				>
					{points.map((p) => (
						<Cell key={p.start_ms} fill={crashFreeFill(p.pct)} />
					))}
				</Bar>
			</BarChart>
		</ChartContainer>
	);
}

function crashFreeFill(pct: number): string {
	if (pct < 0) return "var(--color-border)";
	if (pct >= 99.5) return "var(--color-success)";
	if (pct >= 95) return "var(--color-warning)";
	return "var(--color-error)";
}

export function levelDot(level: string): string {
	switch (level) {
		case "fatal":
		case "error":
			return "bg-error";
		case "warning":
			return "bg-warning";
		default:
			return "bg-muted-foreground";
	}
}

export function fmtInt(n: number): string {
	return n.toLocaleString();
}

export function fmtPct(n: number): string {
	return n < 0 ? m.dashboard_no_data() : `${n.toFixed(1)}%`;
}
