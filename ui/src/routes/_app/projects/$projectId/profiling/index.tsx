import { createFileRoute, Link } from "@tanstack/react-router";
import { Flame } from "lucide-react";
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
import { ApiError, api, type ProfileSummary } from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatDuration } from "#/lib/format";
import { relativeTime } from "#/lib/time";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/profiling/")({
	component: ProfilingPage,
});

function ProfilingPage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const [profiles, setProfiles] = useState<ProfileSummary[] | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.listProfiles(projectId)
			.then((p) => active && setProfiles(p ?? []))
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
				subtitle={m.prof_subtitle()}
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.prof_title() },
				]}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{profiles === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : profiles.length === 0 ? (
				<EmptyState
					icon={Flame}
					title={m.prof_empty_title()}
					description={m.prof_empty_desc()}
				/>
			) : (
				<div className="overflow-hidden rounded-xl border border-border bg-card shadow-sm">
					<Table>
						<TableHeader>
							<TableRow>
								<TableHead>{m.prof_col_transaction()}</TableHead>
								<Th>{m.prof_col_duration()}</Th>
								<Th>{m.prof_col_samples()}</Th>
								<Th>{m.prof_col_threads()}</Th>
								<Th>{m.prof_col_received()}</Th>
							</TableRow>
						</TableHeader>
						<TableBody>
							{profiles.map((p) => (
								<TableRow key={p.id}>
									<TableCell>
										<Link
											to="/projects/$projectId/profiling/$profileId"
											params={{ projectId, profileId: p.id }}
											className="block cursor-pointer truncate font-medium font-mono text-primary hover:underline"
										>
											{p.transaction || m.prof_unknown_txn()}
										</Link>
										<div className="flex items-center gap-2 text-[11px] text-muted-foreground">
											{p.platform ? <span>{p.platform}</span> : null}
											{p.transaction ? (
												<Link
													to="/projects/$projectId/profiling/aggregate"
													params={{ projectId }}
													search={{ transaction: p.transaction }}
													className="cursor-pointer hover:text-primary hover:underline"
												>
													{m.prof_aggregate_row_link()}
												</Link>
											) : null}
										</div>
									</TableCell>
									<Td className="font-medium text-foreground">
										{formatDuration(p.duration_ms)}
									</Td>
									<Td>{p.sample_count.toLocaleString()}</Td>
									<Td>{p.thread_count}</Td>
									<Td>{relativeTime(new Date(p.received_at).toISOString())}</Td>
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
