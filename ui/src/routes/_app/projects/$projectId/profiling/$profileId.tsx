import { createFileRoute, Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { Flamegraph } from "#/components/profile/Flamegraph";
import { Select } from "#/components/ui/select";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api, type ProfileDetail } from "#/lib/api";
import { formatDuration } from "#/lib/format";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/profiling/$profileId",
)({
	component: ProfileDetailPage,
});

function ProfileDetailPage() {
	const { projectId, profileId } = Route.useParams();
	const project = useProject(projectId);
	useDocumentTitle(m.prof_detail_title(), project?.name);
	const [profile, setProfile] = useState<ProfileDetail | null>(null);
	const [thread, setThread] = useState<string | undefined>(undefined);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getProfile(projectId, profileId, thread)
			.then((p) => active && setProfile(p))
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
	}, [projectId, profileId, thread]);

	if (error)
		return <div className="p-3 text-error text-sm sm:p-4">{error}</div>;
	if (!profile) return <FullscreenSpinner />;

	const fg = profile.flamegraph;
	const threads = fg?.threads ?? [];
	const activeThread = fg?.thread_id ?? "";

	return (
		<div className="p-3 sm:p-4">
			<Breadcrumbs
				items={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{
						label: m.prof_title(),
						to: "/projects/$projectId/profiling",
						params: { projectId },
					},
					{ label: profile.transaction || m.prof_detail_title() },
				]}
			/>

			<p className="mt-1 text-muted-foreground text-sm">
				{m.prof_summary({
					samples: profile.sample_count.toLocaleString(),
					duration: formatDuration(profile.duration_ms),
					threads: profile.thread_count,
				})}
			</p>

			<div className="mt-2 flex flex-wrap items-center gap-3">
				{profile.trace_id ? (
					<Link
						to="/projects/$projectId/traces/$traceId"
						params={{ projectId, traceId: profile.trace_id }}
						className="cursor-pointer text-primary text-sm hover:underline"
					>
						{m.prof_view_trace()}
					</Link>
				) : null}
				{profile.transaction ? (
					<Link
						to="/projects/$projectId/profiling/aggregate"
						params={{ projectId }}
						search={{ transaction: profile.transaction }}
						className="cursor-pointer text-primary text-sm hover:underline"
					>
						{m.prof_aggregate_link()}
					</Link>
				) : null}
				{threads.length > 1 ? (
					<label className="flex items-center gap-2 text-sm">
						<span className="text-muted-foreground">
							{m.prof_thread_label()}
						</span>
						<Select
							value={activeThread}
							onChange={(e) => setThread(e.target.value)}
							className="h-8 w-auto"
						>
							{threads.map((t) => (
								<option key={t.id} value={t.id}>
									{t.name} ({t.sample_count.toLocaleString()})
								</option>
							))}
						</Select>
					</label>
				) : null}
			</div>

			<h2 className="mt-5 mb-2 font-medium text-sm">
				{m.prof_flamegraph_title()}
			</h2>
			{fg && fg.sample_count > 0 ? (
				<Flamegraph root={fg.root} />
			) : (
				<p className="rounded-xl border border-border bg-card px-4 py-8 text-center text-muted-foreground text-sm shadow-sm">
					{m.prof_no_samples()}
				</p>
			)}
		</div>
	);
}
