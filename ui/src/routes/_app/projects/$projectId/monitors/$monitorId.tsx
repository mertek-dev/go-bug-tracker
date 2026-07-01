import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Pencil, Trash2 } from "lucide-react";
import { useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { CheckBars } from "#/components/CheckBars";
import { MonitorStatusBadge } from "#/components/MonitorStatusBadge";
import { MonitorDialog } from "#/components/monitor/MonitorDialog";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { FullscreenSpinner } from "#/components/ui/spinner";
import {
	ApiError,
	api,
	type CheckIn,
	type Monitor,
	type UptimeResult,
} from "#/lib/api";
import { formatDuration } from "#/lib/format";
import { relativeTime } from "#/lib/time";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/monitors/$monitorId",
)({
	component: MonitorDetailPage,
});

function MonitorDetailPage() {
	const { projectId, monitorId } = Route.useParams();
	const navigate = useNavigate();
	const project = useProject(projectId);
	const [mon, setMon] = useState<Monitor | null>(null);
	const [checkIns, setCheckIns] = useState<CheckIn[]>([]);
	const [results, setResults] = useState<UptimeResult[]>([]);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);
	const [editOpen, setEditOpen] = useState(false);
	const [tick, setTick] = useState(0);
	useDocumentTitle(mon?.name, project?.name);

	// biome-ignore lint/correctness/useExhaustiveDependencies: tick refetches after an edit
	useEffect(() => {
		let active = true;
		setError("");
		api
			.getMonitor(projectId, monitorId)
			.then((md) => {
				if (!active) return;
				setMon(md);
				if (md.type === "cron") {
					api
						.listCheckIns(projectId, monitorId, 90)
						.then((c) => active && setCheckIns(c ?? []))
						.catch(() => {});
				} else {
					api
						.listUptimeResults(projectId, monitorId, 90)
						.then((r) => active && setResults(r ?? []))
						.catch(() => {});
				}
			})
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		return () => {
			active = false;
		};
	}, [projectId, monitorId, tick]);

	// Realtime: refetch (debounced) when this monitor's status streams an update.
	useEffect(() => {
		const es = new EventSource(`/api/_/projects/${projectId}/monitors/events`);
		let timer: ReturnType<typeof setTimeout> | undefined;
		es.onmessage = (e) => {
			try {
				const d = JSON.parse(e.data);
				if (d.id && d.id !== monitorId) return;
			} catch {
				return;
			}
			clearTimeout(timer);
			timer = setTimeout(() => setTick((t) => t + 1), 600);
		};
		return () => {
			clearTimeout(timer);
			es.close();
		};
	}, [projectId, monitorId]);

	async function toggleEnabled() {
		if (!mon || busy) return;
		setBusy(true);
		try {
			setMon(
				await api.updateMonitor(projectId, monitorId, {
					enabled: !mon.enabled,
				}),
			);
		} finally {
			setBusy(false);
		}
	}

	async function remove() {
		if (!mon || busy) return;
		if (!window.confirm(m.monitor_delete_confirm())) return;
		setBusy(true);
		try {
			await api.deleteMonitor(projectId, monitorId);
			navigate({ to: "/projects/$projectId/monitors", params: { projectId } });
		} finally {
			setBusy(false);
		}
	}

	if (error)
		return <div className="p-3 sm:p-4 text-error text-sm">{error}</div>;
	if (!mon) return <FullscreenSpinner />;

	const upPct =
		results.length > 0
			? (results.filter((r) => r.status === "up").length / results.length) * 100
			: null;

	return (
		<div className="p-3 sm:p-4">
			<Breadcrumbs
				items={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name ?? projectId,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{
						label: m.monitors_title(),
						to: "/projects/$projectId/monitors",
						params: { projectId },
					},
					{ label: mon.name || mon.slug },
				]}
			/>

			<div className="mt-2 flex items-start justify-between gap-4">
				<div className="flex items-center gap-2">
					<MonitorStatusBadge status={mon.status} muted={!mon.enabled} />
					<span className="font-mono text-muted-foreground text-xs">
						{mon.slug}
					</span>
				</div>
				<div className="flex shrink-0 gap-2">
					<Button
						variant="ghost"
						size="sm"
						disabled={busy}
						onClick={() => setEditOpen(true)}
					>
						<Pencil className="size-4" />
						{m.common_edit()}
					</Button>
					<Button
						variant="ghost"
						size="sm"
						disabled={busy}
						onClick={toggleEnabled}
					>
						{mon.enabled ? m.monitor_disable() : m.monitor_enable()}
					</Button>
					<Button variant="ghost" size="sm" disabled={busy} onClick={remove}>
						<Trash2 className="size-4" />
						{m.monitor_delete()}
					</Button>
				</div>
			</div>

			<MonitorDialog
				projectId={projectId}
				open={editOpen}
				onOpenChange={setEditOpen}
				onSaved={() => {
					setEditOpen(false);
					setTick((t) => t + 1);
				}}
				monitor={mon}
			/>

			<Card className="mt-4 grid grid-cols-2 gap-y-2 p-4 sm:grid-cols-3">
				{mon.type === "cron" ? (
					<>
						<Field
							label={m.monitor_schedule_label()}
							value={scheduleText(mon)}
							mono
						/>
						<Field
							label={m.monitor_margin_label()}
							value={m.monitor_minutes({ n: mon.checkin_margin })}
						/>
						<Field
							label={m.monitor_maxruntime_label()}
							value={
								mon.max_runtime > 0
									? m.monitor_minutes({ n: mon.max_runtime })
									: "—"
							}
						/>
						<Field
							label={m.monitor_next_label()}
							value={
								mon.next_expected_at ? relativeTime(mon.next_expected_at) : "—"
							}
						/>
						<Field
							label={m.monitor_last_label()}
							value={mon.last_check_at ? relativeTime(mon.last_check_at) : "—"}
						/>
					</>
				) : (
					<>
						<Field label={m.monitor_url_label()} value={mon.url ?? ""} mono />
						<Field
							label={m.monitor_method_label()}
							value={mon.method ?? "GET"}
						/>
						<Field
							label={m.monitor_interval_label()}
							value={m.monitor_seconds({ n: mon.interval_seconds })}
						/>
						<Field
							label={m.monitor_expected_label()}
							value={
								mon.expected_status > 0 ? String(mon.expected_status) : "2xx"
							}
						/>
						{upPct !== null ? (
							<Field
								label={m.monitor_uptime_pct()}
								value={`${upPct.toFixed(1)}%`}
							/>
						) : null}
						<Field
							label={m.monitor_last_label()}
							value={mon.last_check_at ? relativeTime(mon.last_check_at) : "—"}
						/>
					</>
				)}
			</Card>

			{mon.type === "cron" ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">
						{m.monitor_checkins_title()}
					</h2>
					{checkIns.length === 0 ? (
						<p className="text-muted-foreground text-sm">
							{m.monitor_no_checkins()}
						</p>
					) : (
						<Card className="p-4">
							<CheckBars
								checks={checkIns.map((c) => ({
									id: c.id,
									status: c.status,
									at: c.created_at,
									detail:
										c.duration_ms > 0 ? formatDuration(c.duration_ms) : "",
								}))}
							/>
						</Card>
					)}
				</section>
			) : (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">
						{m.monitor_results_title()}
					</h2>
					{results.length === 0 ? (
						<p className="text-muted-foreground text-sm">
							{m.monitor_no_results()}
						</p>
					) : (
						<Card className="p-4">
							<CheckBars
								checks={results.map((r) => ({
									id: r.id,
									status: r.status,
									at: r.checked_at,
									detail: r.error
										? r.error
										: `${r.status_code} · ${r.latency_ms}ms`,
								}))}
							/>
						</Card>
					)}
				</section>
			)}
		</div>
	);
}

function Field({
	label,
	value,
	mono,
}: {
	label: string;
	value: string;
	mono?: boolean;
}) {
	return (
		<div className="min-w-0">
			<div className="text-muted-foreground text-xs">{label}</div>
			<div
				className={`mt-0.5 truncate text-sm ${mono ? "font-mono" : "font-medium"}`}
			>
				{value}
			</div>
		</div>
	);
}

function scheduleText(mon: Monitor): string {
	if (mon.schedule_type === "interval") {
		return `every ${mon.schedule} ${mon.schedule_unit}`;
	}
	return mon.schedule || "—";
}
