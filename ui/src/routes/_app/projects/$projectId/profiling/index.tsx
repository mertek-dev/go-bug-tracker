import { createFileRoute, Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { PageHeader } from "#/components/PageHeader";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type ProfileSummary } from "#/lib/api";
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
						label: project?.name ?? projectId,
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
				<div className="grid place-items-center rounded-xl border border-border bg-card px-6 py-16 text-center shadow-sm">
					<h2 className="font-medium">{m.prof_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted-foreground text-sm">
						{m.prof_empty_desc()}
					</p>
				</div>
			) : (
				<div className="overflow-x-auto rounded-xl border border-border bg-card shadow-sm">
					<table className="w-full text-sm">
						<thead>
							<tr className="border-border border-b bg-accent/40 text-[11px] text-muted-foreground uppercase tracking-wide">
								<th className="px-3 py-2 text-left font-medium">
									{m.prof_col_transaction()}
								</th>
								<Th>{m.prof_col_duration()}</Th>
								<Th>{m.prof_col_samples()}</Th>
								<Th>{m.prof_col_threads()}</Th>
								<Th>{m.prof_col_received()}</Th>
							</tr>
						</thead>
						<tbody>
							{profiles.map((p) => (
								<tr
									key={p.id}
									className="border-border border-b last:border-b-0 hover:bg-accent/30"
								>
									<td className="px-3 py-2">
										<Link
											to="/projects/$projectId/profiling/$profileId"
											params={{ projectId, profileId: p.id }}
											className="block cursor-pointer truncate font-medium font-mono text-primary hover:underline"
										>
											{p.transaction || m.prof_unknown_txn()}
										</Link>
										{p.platform ? (
											<div className="text-[11px] text-muted-foreground">
												{p.platform}
											</div>
										) : null}
									</td>
									<Td className="font-medium text-foreground">
										{formatDuration(p.duration_ms)}
									</Td>
									<Td>{p.sample_count.toLocaleString()}</Td>
									<Td>{p.thread_count}</Td>
									<Td>{relativeTime(new Date(p.received_at).toISOString())}</Td>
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
