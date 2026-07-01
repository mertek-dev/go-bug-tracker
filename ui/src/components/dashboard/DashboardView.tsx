import { Card } from "#/components/ui/card";
import type { Dashboard } from "#/lib/api";
import { formatDuration } from "#/lib/format";
import { m } from "#/translate/messages.js";
import { fmtInt, fmtPct, WidgetBody } from "./widgets";

// The built-in, curated Overview layout: a fixed KPI row + the standard charts
// and top lists. Custom dashboards (CustomDashboard) reuse the same WidgetBody
// renderers but with a user-arranged widget grid.
export function DashboardView({ data }: { data: Dashboard }) {
	const s = data.summary;
	return (
		<div className="space-y-4">
			<div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
				<Kpi label={m.dashboard_kpi_events()} value={fmtInt(s.events)} />
				<Kpi
					label={m.dashboard_kpi_new_issues()}
					value={fmtInt(s.new_issues)}
				/>
				<Kpi
					label={m.dashboard_kpi_unresolved()}
					value={fmtInt(s.unresolved_issues)}
				/>
				<Kpi
					label={m.dashboard_kpi_crash_free()}
					value={fmtPct(s.crash_free_sessions)}
				/>
				<Kpi
					label={m.dashboard_kpi_p95()}
					value={
						s.transactions > 0
							? formatDuration(s.p95_ms)
							: m.dashboard_no_data()
					}
				/>
				<Kpi label={m.dashboard_kpi_uptime()} value={fmtPct(s.uptime_pct)} />
			</div>

			<div className="grid gap-4 lg:grid-cols-2">
				<WidgetCard title={m.dashboard_volume_title()}>
					<WidgetBody type="event_volume" data={data} />
				</WidgetCard>
				<WidgetCard title={m.dashboard_crashfree_title()}>
					<WidgetBody type="crash_free" data={data} />
				</WidgetCard>
			</div>

			<div className="grid gap-4 lg:grid-cols-2">
				<WidgetCard title={m.dashboard_top_issues()}>
					<WidgetBody type="top_issues" config={{ limit: 5 }} data={data} />
				</WidgetCard>
				<WidgetCard title={m.dashboard_top_txns()}>
					<WidgetBody type="top_txns" config={{ limit: 5 }} data={data} />
				</WidgetCard>
			</div>

			{data.projects && data.projects.length > 0 ? (
				<WidgetCard title={m.dashboard_per_project()}>
					<WidgetBody type="projects" data={data} />
				</WidgetCard>
			) : null}
		</div>
	);
}

function Kpi({ label, value }: { label: string; value: string }) {
	return (
		<Card className="p-3">
			<div className="text-muted-foreground text-xs">{label}</div>
			<div className="mt-1 font-semibold text-xl tabular-nums">{value}</div>
		</Card>
	);
}

function WidgetCard({
	title,
	children,
}: {
	title: string;
	children: React.ReactNode;
}) {
	return (
		<Card className="p-4">
			<h2 className="mb-3 font-medium text-sm">{title}</h2>
			{children}
		</Card>
	);
}
