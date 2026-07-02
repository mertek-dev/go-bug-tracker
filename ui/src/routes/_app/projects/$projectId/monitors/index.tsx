import { createFileRoute, Link } from "@tanstack/react-router";
import { Activity, Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { EmptyState } from "#/components/EmptyState";
import { MonitorDialog } from "#/components/monitor/MonitorDialog";
import { PageHeader } from "#/components/PageHeader";
import { UptimeBars } from "#/components/UptimeBars";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Monitor, type MonitorUptime } from "#/lib/api";
import { monitorStatusText, monitorStatusTextColor } from "#/lib/monitorStatus";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/monitors/")({
	component: MonitorsPage,
});

function MonitorsPage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const [monitors, setMonitors] = useState<Monitor[] | null>(null);
	const [uptime, setUptime] = useState<Record<string, MonitorUptime>>({});
	const [error, setError] = useState("");
	const [dialogOpen, setDialogOpen] = useState(false);

	const load = useCallback(() => {
		Promise.all([
			api.listMonitors(projectId),
			api.listMonitorsUptime(projectId).catch(() => ({})),
		])
			.then(([ms, up]) => {
				setMonitors(ms ?? []);
				setUptime(up ?? {});
			})
			.catch((e) =>
				setError(e instanceof ApiError ? e.message : m.common_error_network()),
			);
	}, [projectId]);

	useEffect(() => {
		load();
	}, [load]);

	// Realtime: an SSE stream pushes status changes; refetch (debounced) on each.
	useEffect(() => {
		const es = new EventSource(`/api/_/projects/${projectId}/monitors/events`);
		let timer: ReturnType<typeof setTimeout> | undefined;
		es.onmessage = () => {
			clearTimeout(timer);
			timer = setTimeout(load, 600);
		};
		return () => {
			clearTimeout(timer);
			es.close();
		};
	}, [projectId, load]);

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.monitors_title() },
				]}
				subtitle={m.monitors_desc()}
				docTitle={m.monitors_title()}
				actions={
					<Button size="sm" onClick={() => setDialogOpen(true)}>
						<Plus className="size-4" />
						{m.monitor_new_uptime()}
					</Button>
				}
			/>

			<MonitorDialog
				projectId={projectId}
				open={dialogOpen}
				onOpenChange={setDialogOpen}
				onSaved={() => {
					setDialogOpen(false);
					load();
				}}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{monitors === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : monitors.length === 0 ? (
				<EmptyState
					icon={Activity}
					title={m.monitors_empty_title()}
					description={m.monitors_empty_desc()}
				/>
			) : (
				<div className="space-y-3">
					{monitors.map((mon) => (
						<MonitorCard
							key={mon.id}
							projectId={projectId}
							monitor={mon}
							uptime={uptime[mon.id]}
						/>
					))}
				</div>
			)}
		</div>
	);
}

function MonitorCard({
	projectId,
	monitor,
	uptime,
}: {
	projectId: string;
	monitor: Monitor;
	uptime?: MonitorUptime;
}) {
	const pct = uptime?.uptime_pct;
	return (
		<Card className="p-4">
			<div className="mb-3 flex items-center justify-between gap-3">
				<Link
					to="/projects/$projectId/monitors/$monitorId"
					params={{ projectId, monitorId: monitor.id }}
					className="min-w-0 cursor-pointer truncate font-semibold text-foreground hover:text-primary"
				>
					{monitor.name || monitor.slug}
				</Link>
				<span
					className={`shrink-0 font-medium text-sm ${
						monitor.enabled
							? monitorStatusTextColor(monitor.status)
							: "text-muted-foreground"
					}`}
				>
					{monitor.enabled
						? monitorStatusText(monitor.status)
						: m.monitor_disable()}
				</span>
			</div>

			{uptime && uptime.buckets.length > 0 ? (
				<UptimeBars buckets={uptime.buckets} />
			) : (
				<div className="h-8 rounded-sm bg-accent/40" />
			)}

			<div className="mt-2 flex items-center justify-between text-muted-foreground text-xs">
				<span>{m.monitor_days_ago()}</span>
				<span className="font-medium text-foreground">
					{pct !== undefined && pct > 0
						? m.monitor_uptime_pct_label({ pct: pct.toFixed(2) })
						: monitor.type === "cron"
							? monitor.schedule || "—"
							: monitor.url}
				</span>
				<span>{m.monitor_today()}</span>
			</div>
		</Card>
	);
}
