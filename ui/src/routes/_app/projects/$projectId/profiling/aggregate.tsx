import { createFileRoute } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { Flamegraph } from "#/components/profile/Flamegraph";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { type AggregateFlamegraph, ApiError, api } from "#/lib/api";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/profiling/aggregate",
)({
	validateSearch: (search: Record<string, unknown>) => ({
		transaction:
			typeof search.transaction === "string" ? search.transaction : "",
	}),
	component: AggregatePage,
});

function AggregatePage() {
	const { projectId } = Route.useParams();
	const { transaction } = Route.useSearch();
	const project = useProject(projectId);
	useDocumentTitle(m.prof_aggregate_title(), project?.name);
	const [agg, setAgg] = useState<AggregateFlamegraph | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		if (!transaction) {
			setError(m.prof_aggregate_missing_txn());
			return;
		}
		let active = true;
		setError("");
		setAgg(null);
		api
			.aggregateProfile(projectId, transaction)
			.then((a) => active && setAgg(a))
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
	}, [projectId, transaction]);

	if (error)
		return <div className="p-3 text-error text-sm sm:p-4">{error}</div>;
	if (!agg) return <FullscreenSpinner />;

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
					{ label: m.prof_aggregate_title() },
				]}
			/>

			<h1 className="mt-3 truncate font-mono font-semibold text-foreground text-lg">
				{agg.transaction}
			</h1>
			<p className="mt-1 text-muted-foreground text-sm">
				{m.prof_aggregate_subtitle()}
			</p>
			<p className="tabular mt-1 text-muted-foreground text-sm">
				{m.prof_aggregate_stats({
					profiles: agg.profile_count.toLocaleString(),
					samples: agg.sample_count.toLocaleString(),
				})}
				{agg.truncated
					? ` · ${m.prof_aggregate_truncated({ limit: agg.profile_count })}`
					: ""}
			</p>

			<h2 className="mt-5 mb-2 font-medium text-sm">
				{m.prof_aggregate_title()}
			</h2>
			{agg.sample_count > 0 ? (
				<Flamegraph root={agg.root} />
			) : (
				<p className="rounded-xl border border-border bg-card px-4 py-8 text-center text-muted-foreground text-sm shadow-sm">
					{m.prof_aggregate_empty()}
				</p>
			)}
		</div>
	);
}
