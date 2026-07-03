import { createFileRoute, Link } from "@tanstack/react-router";
import { Code2, Plus, RotateCcw, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Project } from "#/lib/api";
import { findPlatform } from "#/lib/platforms";
import { relativeTime } from "#/lib/time";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { invalidateProject } from "#/lib/useProject";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/")({
	component: ProjectsPage,
});

const newProjectButton =
	"inline-flex h-8 cursor-pointer items-center gap-2 rounded-md bg-primary px-3 font-medium text-primary-foreground text-sm transition-colors hover:bg-primary/90";

function ProjectsPage() {
	const [projects, setProjects] = useState<Project[] | null>(null);
	const [pending, setPending] = useState<Project[]>([]);
	const [error, setError] = useState("");
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	useDocumentTitle(m.projects_title());

	const reload = useCallback(() => {
		api
			.listProjects()
			.then((ps) => setProjects(ps ?? []))
			.catch((e) =>
				setError(e instanceof ApiError ? e.message : m.common_error_network()),
			);
		// Pending-delete listing is admin-only; ignore errors for members.
		if (isAdmin) {
			api
				.listPendingDeleteProjects()
				.then((ps) => setPending(ps ?? []))
				.catch(() => setPending([]));
		}
	}, [isAdmin]);

	useEffect(reload, [reload]);

	const [restoringId, setRestoringId] = useState("");
	const restore = useCallback(
		async (id: string) => {
			setRestoringId(id);
			setError("");
			try {
				await api.restoreProject(id);
				invalidateProject(id);
				reload();
			} catch (e) {
				setError(e instanceof ApiError ? e.message : m.common_error_network());
			} finally {
				setRestoringId("");
			}
		},
		[reload],
	);

	return (
		<div className="p-3 sm:p-4">
			<header className="mb-6 flex items-start justify-between">
				<Breadcrumbs items={[{ label: m.projects_title() }]} />
				<Link to="/projects/new" className={newProjectButton}>
					<Plus className="size-4" />
					{m.projects_new()}
				</Link>
			</header>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{projects === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : projects.length === 0 ? (
				<Card className="grid place-items-center px-6 py-16 text-center">
					<h2 className="font-medium">{m.projects_empty_title()}</h2>
					<p className="mt-1 mb-4 max-w-xs text-muted-foreground text-sm">
						{m.projects_empty_desc()}
					</p>
					<Link to="/projects/new" className={newProjectButton}>
						<Plus className="size-4" />
						{m.projects_new()}
					</Link>
				</Card>
			) : (
				<ul className="space-y-2">
					{projects.map((p) => {
						const plat = findPlatform(p.platform);
						const Icon = plat?.Icon ?? Code2;
						const mono = plat?.mono ?? !plat;
						return (
							<li key={p.id}>
								<Link
									to="/projects/$projectId"
									params={{ projectId: p.id }}
									className="block cursor-pointer"
								>
									<Card className="flex items-center gap-3 px-4 py-3 transition-colors hover:border-primary/50">
										<span className="grid size-9 shrink-0 place-items-center rounded-md border border-border bg-background">
											<Icon
												size={18}
												color={mono ? "currentColor" : "default"}
												className="text-foreground"
											/>
										</span>
										<div className="min-w-0 flex-1">
											<div className="truncate font-medium">{p.name}</div>
											<div className="text-muted-foreground text-xs">
												{plat?.name ?? p.platform ?? "—"}
											</div>
										</div>
										<div className="tabular text-muted-foreground text-sm">
											{m.projects_count_issues({ count: p.issue_count })}
										</div>
									</Card>
								</Link>
							</li>
						);
					})}
				</ul>
			)}

			{pending.length > 0 ? (
				<section className="mt-8">
					<h2 className="mb-2 flex items-center gap-2 font-medium text-muted-foreground text-sm">
						<Trash2 className="size-4" />
						{m.projects_pending_delete_title()}
					</h2>
					<ul className="space-y-2">
						{pending.map((p) => {
							const busy = restoringId === p.id;
							return (
								<li key={p.id}>
									<Card className="flex flex-col gap-3 px-4 py-3 sm:flex-row sm:items-center">
										<div className="flex min-w-0 flex-1 items-center gap-3">
											<span className="grid size-9 shrink-0 place-items-center rounded-md border border-border bg-background text-muted-foreground">
												<Trash2 size={16} />
											</span>
											<div className="min-w-0">
												<div className="truncate font-medium text-muted-foreground">
													{p.name}
												</div>
												<div className="text-muted-foreground text-xs">
													{p.purge_at
														? m.projects_pending_delete_when({
																when: relativeTime(p.purge_at),
															})
														: null}
												</div>
											</div>
										</div>
										<Button
											variant="secondary"
											size="sm"
											disabled={busy}
											onClick={() => restore(p.id)}
											className="shrink-0 max-sm:w-full"
										>
											{busy ? (
												<Spinner className="size-4" />
											) : (
												<RotateCcw className="size-4" />
											)}
											{m.project_restore()}
										</Button>
									</Card>
								</li>
							);
						})}
					</ul>
				</section>
			) : null}
		</div>
	);
}
