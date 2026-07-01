import { createFileRoute } from "@tanstack/react-router";
import { Gauge } from "lucide-react";
import { useEffect, useState } from "react";
import { EmptyState } from "#/components/EmptyState";
import { PageHeader } from "#/components/PageHeader";
import { Spinner } from "#/components/ui/spinner";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "#/components/ui/table";
import { ApiError, api, type TxStat } from "#/lib/api";
import { cn } from "#/lib/cn";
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
						label: project?.name,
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
				<EmptyState
					icon={Gauge}
					title={m.perf_empty_title()}
					description={m.perf_empty_desc()}
				/>
			) : (
				<div className="overflow-hidden rounded-xl border border-border bg-card shadow-sm">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead>{m.perf_col_transaction()}</TableHead>
								<Th>{m.perf_col_count()}</Th>
								<Th>{m.perf_col_p50()}</Th>
								<Th>{m.perf_col_p75()}</Th>
								<Th>{m.perf_col_p95()}</Th>
								<Th>{m.perf_col_p99()}</Th>
								<Th>{m.perf_col_tpm()}</Th>
							</TableRow>
						</TableHeader>
						<TableBody>
							{stats.map((t) => (
								<TableRow key={t.transaction}>
									<TableCell>
										<div className="truncate font-medium font-mono">
											{t.transaction}
										</div>
										{t.op ? (
											<div className="text-[11px] text-muted-foreground">
												{t.op}
											</div>
										) : null}
									</TableCell>
									<Td>{t.count.toLocaleString()}</Td>
									<Td>{formatDuration(t.p50)}</Td>
									<Td>{formatDuration(t.p75)}</Td>
									<Td className="font-medium text-foreground">
										{formatDuration(t.p95)}
									</Td>
									<Td>{formatDuration(t.p99)}</Td>
									<Td>{t.tpm.toFixed(2)}</Td>
								</TableRow>
							))}
						</TableBody>
					</Table>
				</div>
			)}
		</div>
	);
}

function Th({ children }: { children: React.ReactNode }) {
	return <TableHead className="text-right">{children}</TableHead>;
}

function Td({
	children,
	className,
}: {
	children: React.ReactNode;
	className?: string;
}) {
	return (
		<TableCell
			className={cn("text-right text-muted-foreground tabular", className)}
		>
			{children}
		</TableCell>
	);
}
