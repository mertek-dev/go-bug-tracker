import { createFileRoute, Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { PageHeader } from "#/components/PageHeader";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Release } from "#/lib/api";
import { crashFreeColor, formatPercent } from "#/lib/health";
import { relativeTime } from "#/lib/time";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/releases/")({
	component: ReleasesPage,
});

function ReleasesPage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const [releases, setReleases] = useState<Release[] | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.listReleases(projectId)
			.then((r) => active && setReleases(r ?? []))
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
	}, [projectId]);

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.releases_title() },
				]}
				subtitle={m.releases_desc()}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{releases === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : releases.length === 0 ? (
				<Card className="grid place-items-center px-6 py-16 text-center">
					<h2 className="font-medium">{m.releases_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted-foreground text-sm">
						{m.releases_empty_desc()}
					</p>
				</Card>
			) : (
				<ul className="space-y-2">
					{releases.map((r) => (
						<li key={r.id}>
							<Link
								to="/projects/$projectId/releases/$releaseId"
								params={{ projectId, releaseId: r.id }}
								className="block cursor-pointer"
							>
								<Card className="flex items-center gap-3 px-4 py-3 transition-colors hover:border-primary/50">
									<div className="min-w-0 flex-1 truncate font-medium font-mono text-sm">
										{r.version}
									</div>
									<CrashFreeStat value={r.crash_free_sessions} />
									<Stat
										value={r.event_count}
										label={m.releases_events_label()}
									/>
									<Stat
										value={r.new_issue_count}
										label={m.releases_new_issues_label()}
									/>
									{r.last_event_at ? (
										<div className="hidden w-24 shrink-0 text-right text-muted-foreground text-xs sm:block">
											{relativeTime(r.last_event_at)}
										</div>
									) : null}
								</Card>
							</Link>
						</li>
					))}
				</ul>
			)}
		</div>
	);
}

function Stat({ value, label }: { value: number; label: string }) {
	return (
		<div className="w-16 shrink-0 text-right">
			<div className="tabular font-medium text-sm">
				{value.toLocaleString()}
			</div>
			<div className="text-[10px] text-muted-foreground uppercase tracking-wide">
				{label}
			</div>
		</div>
	);
}

function CrashFreeStat({ value }: { value?: number }) {
	return (
		<div className="hidden w-20 shrink-0 text-right sm:block">
			<div
				className={`tabular font-medium text-sm ${
					value === undefined ? "text-muted-foreground" : crashFreeColor(value)
				}`}
			>
				{value === undefined ? "—" : formatPercent(value)}
			</div>
			<div className="text-[10px] text-muted-foreground uppercase tracking-wide">
				{m.releases_crash_free_label()}
			</div>
		</div>
	);
}
