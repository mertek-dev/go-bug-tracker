import { createFileRoute, Link } from "@tanstack/react-router";
import { Rocket } from "lucide-react";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { Card } from "#/components/ui/card";
import { Input } from "#/components/ui/input";
import { FullscreenSpinner } from "#/components/ui/spinner";
import {
	ApiError,
	api,
	type Deploy,
	type Issue,
	type Release,
} from "#/lib/api";
import { crashFreeColor, formatPercent } from "#/lib/health";
import { relativeTime } from "#/lib/time";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/releases/$releaseId",
)({
	component: ReleaseDetailPage,
});

function ReleaseDetailPage() {
	const { projectId, releaseId } = Route.useParams();
	const project = useProject(projectId);
	const [release, setRelease] = useState<Release | null>(null);
	const [issues, setIssues] = useState<Issue[]>([]);
	const [regressions, setRegressions] = useState<Issue[]>([]);
	const [deploys, setDeploys] = useState<Deploy[]>([]);
	const [error, setError] = useState("");
	useDocumentTitle(release?.version, project?.name);

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getRelease(releaseId)
			.then((r) => {
				if (!active) return;
				setRelease(r);
				api
					.listIssues(projectId, { query: `release:${r.version}` })
					.then((p) => active && setIssues(p.data))
					.catch(() => {});
				api
					.listIssues(projectId, { regressed_in: r.version })
					.then((p) => active && setRegressions(p.data))
					.catch(() => {});
				api
					.listDeploys(releaseId)
					.then((d) => active && setDeploys(d ?? []))
					.catch(() => {});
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
	}, [projectId, releaseId]);

	if (error)
		return <div className="p-3 sm:p-4 text-error text-sm">{error}</div>;
	if (!release) return <FullscreenSpinner />;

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
						label: m.releases_title(),
						to: "/projects/$projectId/releases",
						params: { projectId },
					},
					{ label: release.version, mono: true },
				]}
			/>

			<h2 className="mt-6 mb-3 font-medium text-sm">
				{m.release_health_title()}
			</h2>
			{release.total_sessions === 0 ? (
				<Card className="px-4 py-6 text-center text-muted-foreground text-sm">
					{m.release_no_session_data()}
				</Card>
			) : (
				<Card className="grid grid-cols-2 gap-y-1 sm:grid-cols-3">
					<Stat
						label={m.release_crash_free_sessions_label()}
						value={pctOrDash(release.crash_free_sessions)}
					/>
					<Stat
						label={m.release_crash_free_users_label()}
						value={pctOrDash(release.crash_free_users)}
					/>
					<Stat
						label={m.release_adoption_label()}
						value={
							release.adoption === undefined
								? "—"
								: formatPercent(release.adoption)
						}
					/>
					<Stat
						label={m.release_sessions_label()}
						value={release.total_sessions.toLocaleString()}
					/>
					<Stat
						label={m.release_crashed_label()}
						value={release.crashed_sessions.toLocaleString()}
					/>
					<Stat
						label={m.release_users_label()}
						value={release.total_users.toLocaleString()}
					/>
				</Card>
			)}

			<h2 className="mt-6 mb-3 font-medium text-sm">
				{m.release_activity_title()}
			</h2>
			<Card className="flex divide-x divide-border">
				<Stat
					label={m.releases_events_label()}
					value={release.event_count.toLocaleString()}
				/>
				<Stat
					label={m.releases_new_issues_label()}
					value={release.new_issue_count.toLocaleString()}
				/>
				{release.first_event_at ? (
					<Stat
						label={m.issue_first_seen()}
						value={relativeTime(release.first_event_at)}
					/>
				) : null}
				{release.last_event_at ? (
					<Stat
						label={m.issue_last_seen()}
						value={relativeTime(release.last_event_at)}
					/>
				) : null}
			</Card>

			<DeploysSection
				releaseId={releaseId}
				deploys={deploys}
				onCreated={(d) => setDeploys((cur) => [d, ...cur])}
			/>

			{regressions.length > 0 ? (
				<>
					<h2 className="mt-6 mb-3 font-medium text-sm">
						{m.release_regressions_title()}
					</h2>
					<IssueList projectId={projectId} issues={regressions} />
				</>
			) : null}

			<h2 className="mt-6 mb-3 font-medium text-sm">
				{m.release_issues_title()}
			</h2>
			{issues.length === 0 ? (
				<p className="text-muted-foreground text-sm">{m.release_no_issues()}</p>
			) : (
				<IssueList projectId={projectId} issues={issues} />
			)}
		</div>
	);
}

function pctOrDash(pct?: number): ReactNode {
	if (pct === undefined) return "—";
	return <span className={crashFreeColor(pct)}>{formatPercent(pct)}</span>;
}

function DeploysSection({
	releaseId,
	deploys,
	onCreated,
}: {
	releaseId: string;
	deploys: Deploy[];
	onCreated: (d: Deploy) => void;
}) {
	const [environment, setEnvironment] = useState("");
	const [name, setName] = useState("");
	const [url, setUrl] = useState("");
	const [busy, setBusy] = useState(false);
	const [err, setErr] = useState("");

	async function submit(e: FormEvent) {
		e.preventDefault();
		if (!environment.trim() || busy) return;
		setBusy(true);
		setErr("");
		try {
			const d = await api.createDeploy(releaseId, {
				environment: environment.trim(),
				name: name.trim() || undefined,
				url: url.trim() || undefined,
			});
			onCreated(d);
			setEnvironment("");
			setName("");
			setUrl("");
		} catch (e2) {
			setErr(e2 instanceof ApiError ? e2.message : m.common_error_generic());
		} finally {
			setBusy(false);
		}
	}

	return (
		<>
			<h2 className="mt-6 mb-3 font-medium text-sm">
				{m.release_deploys_title()}
			</h2>
			<form onSubmit={submit} className="mb-3 flex flex-wrap items-end gap-2">
				<Input
					value={environment}
					onChange={(e) => setEnvironment(e.target.value)}
					placeholder={m.release_deploy_env()}
					className="w-40"
				/>
				<Input
					value={name}
					onChange={(e) => setName(e.target.value)}
					placeholder={m.release_deploy_name()}
					className="w-40"
				/>
				<Input
					value={url}
					onChange={(e) => setUrl(e.target.value)}
					placeholder={m.release_deploy_url()}
					className="w-56"
				/>
				<button
					type="submit"
					disabled={busy || !environment.trim()}
					className="inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border px-3 py-1.5 text-foreground text-sm hover:border-primary/50 disabled:opacity-50"
				>
					<Rocket className="size-4" />
					{m.release_deploy_record()}
				</button>
			</form>
			{err ? <p className="mb-2 text-error text-sm">{err}</p> : null}
			{deploys.length === 0 ? (
				<p className="text-muted-foreground text-sm">
					{m.release_no_deploys()}
				</p>
			) : (
				<ul className="space-y-2">
					{deploys.map((d) => (
						<li key={d.id}>
							<Card className="flex items-center gap-3 px-4 py-3">
								<span className="rounded bg-accent px-2 py-0.5 font-medium font-mono text-xs">
									{d.environment}
								</span>
								<div className="min-w-0 flex-1 truncate text-sm">
									{d.url ? (
										<a
											href={d.url}
											target="_blank"
											rel="noreferrer"
											className="cursor-pointer text-primary hover:underline"
										>
											{d.name || d.url}
										</a>
									) : (
										d.name || <span className="text-muted-foreground">—</span>
									)}
								</div>
								<span className="shrink-0 text-muted-foreground text-xs">
									{relativeTime(d.created_at)}
								</span>
							</Card>
						</li>
					))}
				</ul>
			)}
		</>
	);
}

function IssueList({
	projectId,
	issues,
}: {
	projectId: string;
	issues: Issue[];
}) {
	return (
		<ul className="space-y-2">
			{issues.map((i) => (
				<li key={i.id}>
					<Link
						to="/projects/$projectId/issues/$issueId"
						params={{ projectId, issueId: i.id }}
						className="block cursor-pointer"
					>
						<Card className="flex items-center gap-3 px-4 py-3 transition-colors hover:border-primary/50">
							<SeverityDot level={i.level} />
							<div className="min-w-0 flex-1">
								<div className="truncate font-medium font-mono text-sm">
									{i.type}
								</div>
								<div className="truncate text-muted-foreground text-xs">
									{i.value || i.culprit}
								</div>
							</div>
							<div className="tabular shrink-0 text-muted-foreground text-sm">
								{i.times_seen.toLocaleString()}
							</div>
						</Card>
					</Link>
				</li>
			))}
		</ul>
	);
}

function Stat({ label, value }: { label: string; value: ReactNode }) {
	return (
		<div className="px-4 py-3">
			<div className="text-muted-foreground text-xs">{label}</div>
			<div className="mt-0.5 font-medium text-sm">{value}</div>
		</div>
	);
}
