import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { Card } from "#/components/ui/card";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api, type Issue, type Release } from "#/lib/api";
import { crashFreeColor, formatPercent } from "#/lib/health";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/releases/$releaseId",
)({
	component: ReleaseDetailPage,
});

function ReleaseDetailPage() {
	const { projectId, releaseId } = Route.useParams();
	const [release, setRelease] = useState<Release | null>(null);
	const [issues, setIssues] = useState<Issue[]>([]);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getRelease(releaseId)
			.then((r) => {
				if (!active) return;
				setRelease(r);
				// Issues recorded against this release (release is a synthetic tag).
				api
					.listIssues(projectId, { query: `release:${r.version}` })
					.then((p) => active && setIssues(p.data))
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

	if (error) return <div className="px-6 py-8 text-error text-sm">{error}</div>;
	if (!release) return <FullscreenSpinner />;

	return (
		<div className="px-6 py-8">
			<Link
				to="/projects/$projectId/releases"
				params={{ projectId }}
				className="mb-4 inline-flex cursor-pointer items-center gap-1 text-muted text-sm hover:text-fg"
			>
				<ArrowLeft className="size-4" />
				{m.release_back()}
			</Link>

			<h1 className="font-mono font-semibold text-lg">{release.version}</h1>

			<h2 className="mt-6 mb-3 font-medium text-sm">
				{m.release_health_title()}
			</h2>
			{release.total_sessions === 0 ? (
				<Card className="px-4 py-6 text-center text-muted text-sm">
					{m.release_no_session_data()}
				</Card>
			) : (
				<Card className="grid grid-cols-2 divide-border sm:grid-cols-4 sm:divide-x">
					<Stat
						label={m.releases_crash_free_label()}
						value={
							release.crash_free_sessions === undefined ? (
								"—"
							) : (
								<span className={crashFreeColor(release.crash_free_sessions)}>
									{formatPercent(release.crash_free_sessions)}
								</span>
							)
						}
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

			<h2 className="mt-6 mb-3 font-medium text-sm">
				{m.release_issues_title()}
			</h2>
			{issues.length === 0 ? (
				<p className="text-muted text-sm">{m.release_no_issues()}</p>
			) : (
				<ul className="space-y-2">
					{issues.map((i) => (
						<li key={i.id}>
							<Link
								to="/projects/$projectId/issues/$issueId"
								params={{ projectId, issueId: i.id }}
								className="block cursor-pointer"
							>
								<Card className="flex items-center gap-3 px-4 py-3 transition-colors hover:border-accent/50">
									<SeverityDot level={i.level} />
									<div className="min-w-0 flex-1">
										<div className="truncate font-medium font-mono text-sm">
											{i.type}
										</div>
										<div className="truncate text-muted text-xs">
											{i.value || i.culprit}
										</div>
									</div>
									<div className="tabular shrink-0 text-muted text-sm">
										{i.times_seen.toLocaleString()}
									</div>
								</Card>
							</Link>
						</li>
					))}
				</ul>
			)}
		</div>
	);
}

function Stat({ label, value }: { label: string; value: ReactNode }) {
	return (
		<div className="flex-1 px-4 py-3">
			<div className="text-muted text-xs">{label}</div>
			<div className="mt-0.5 font-medium text-sm">{value}</div>
		</div>
	);
}
