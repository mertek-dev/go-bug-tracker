import { createFileRoute } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { PageHeader } from "#/components/PageHeader";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type TxStat } from "#/lib/api";
import { formatDuration } from "#/lib/format";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/performance/")({
	component: PerformancePage,
});

function PerformancePage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const [stats, setStats] = useState<TxStat[] | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.listPerformance(projectId)
			.then((s) => active && setStats(s ?? []))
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
				subtitle={m.perf_subtitle()}
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name ?? projectId,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.perf_title() },
				]}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{stats === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : stats.length === 0 ? (
				<div className="grid place-items-center rounded-xl border border-border bg-card px-6 py-16 text-center shadow-sm">
					<h2 className="font-medium">{m.perf_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted-foreground text-sm">
						{m.perf_empty_desc()}
					</p>
				</div>
			) : (
				<div className="overflow-x-auto rounded-xl border border-border bg-card shadow-sm">
					<table className="w-full text-sm">
						<thead>
							<tr className="border-border border-b bg-accent/40 text-[11px] text-muted-foreground uppercase tracking-wide">
								<th className="px-3 py-2 text-left font-medium">
									{m.perf_col_transaction()}
								</th>
								<Th>{m.perf_col_count()}</Th>
								<Th>{m.perf_col_p50()}</Th>
								<Th>{m.perf_col_p75()}</Th>
								<Th>{m.perf_col_p95()}</Th>
								<Th>{m.perf_col_p99()}</Th>
								<Th>{m.perf_col_tpm()}</Th>
							</tr>
						</thead>
						<tbody>
							{stats.map((t) => (
								<tr
									key={t.transaction}
									className="border-border border-b last:border-b-0 hover:bg-accent/30"
								>
									<td className="px-3 py-2">
										<div className="truncate font-medium font-mono">
											{t.transaction}
										</div>
										{t.op ? (
											<div className="text-[11px] text-muted-foreground">
												{t.op}
											</div>
										) : null}
									</td>
									<Td>{t.count.toLocaleString()}</Td>
									<Td>{formatDuration(t.p50)}</Td>
									<Td>{formatDuration(t.p75)}</Td>
									<Td className="font-medium text-foreground">
										{formatDuration(t.p95)}
									</Td>
									<Td>{formatDuration(t.p99)}</Td>
									<Td>{t.tpm.toFixed(2)}</Td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
			)}
		</div>
	);
}

function Th({ children }: { children: React.ReactNode }) {
	return <th className="px-3 py-2 text-right font-medium">{children}</th>;
}

function Td({
	children,
	className,
}: {
	children: React.ReactNode;
	className?: string;
}) {
	return (
		<td
			className={`tabular px-3 py-2 text-right text-muted-foreground ${className ?? ""}`}
		>
			{children}
		</td>
	);
}
