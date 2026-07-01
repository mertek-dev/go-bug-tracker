import { createFileRoute, Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { SpanWaterfall } from "#/components/issue/TraceWaterfall";
import { Card } from "#/components/ui/card";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api, type TraceData } from "#/lib/api";
import { formatDuration } from "#/lib/format";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/traces/$traceId",
)({
	component: TracePage,
});

function TracePage() {
	const { projectId, traceId } = Route.useParams();
	const project = useProject(projectId);
	useDocumentTitle(m.trace_title(), project?.name);
	const [trace, setTrace] = useState<TraceData | null>(null);
	const [profileId, setProfileId] = useState<string | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getTrace(projectId, traceId)
			.then((t) => active && setTrace(t))
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		// Best-effort: surface a "View profile" link if a profile was captured on
		// this trace.
		api
			.listProfiles(projectId, { trace: traceId, limit: 1 })
			.then((ps) => active && setProfileId(ps?.[0]?.id ?? null))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [projectId, traceId]);

	if (error)
		return <div className="p-3 sm:p-4 text-error text-sm">{error}</div>;
	if (!trace) return <FullscreenSpinner />;

	const spans = trace.spans;
	const start = spans.length ? Math.min(...spans.map((x) => x.start_ms)) : 0;
	const end = spans.length ? Math.max(...spans.map((x) => x.end_ms)) : 0;
	const total = Math.max(1, end - start);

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
						label: m.perf_title(),
						to: "/projects/$projectId/performance",
						params: { projectId },
					},
					{ label: m.trace_title() },
				]}
			/>
			<p className="mt-1 font-mono text-muted-foreground text-xs">
				{trace.trace_id}
			</p>
			<p className="mt-1 text-muted-foreground text-sm">
				{m.trace_summary({
					spans: spans.length,
					duration: formatDuration(total),
				})}
			</p>

			{profileId ? (
				<Link
					to="/projects/$projectId/profiling/$profileId"
					params={{ projectId, profileId }}
					className="mt-1 inline-block cursor-pointer text-primary text-sm hover:underline"
				>
					{m.trace_view_profile()}
				</Link>
			) : null}

			{trace.errors.length > 0 ? (
				<section className="mt-5">
					<h2 className="mb-2 font-medium text-sm">{m.trace_errors_title()}</h2>
					<ul className="space-y-2">
						{trace.errors.map((e) => (
							<li key={e.event_id}>
								<Link
									to="/projects/$projectId/issues/$issueId"
									params={{ projectId, issueId: e.issue_id }}
									className="block cursor-pointer"
								>
									<Card className="flex items-center gap-3 px-4 py-2.5 transition-colors hover:border-primary/50">
										<SeverityDot level={e.level} />
										<span className="truncate font-medium font-mono text-sm">
											{e.type}
										</span>
										<span className="truncate text-muted-foreground text-xs">
											{e.value}
										</span>
									</Card>
								</Link>
							</li>
						))}
					</ul>
				</section>
			) : null}

			<h2 className="mt-5 mb-2 font-medium text-sm">
				{m.trace_waterfall_title()}
			</h2>
			<SpanWaterfall spans={spans} />
		</div>
	);
}
