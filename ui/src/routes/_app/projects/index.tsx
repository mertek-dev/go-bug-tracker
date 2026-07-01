import { createFileRoute, Link } from "@tanstack/react-router";
import { Code2, Plus } from "lucide-react";
import { useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Project } from "#/lib/api";
import { findPlatform } from "#/lib/platforms";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/")({
	component: ProjectsPage,
});

const newProjectButton =
	"inline-flex h-8 cursor-pointer items-center gap-2 rounded-md bg-primary px-3 font-medium text-primary-foreground text-sm transition-colors hover:bg-primary/90";

function ProjectsPage() {
	const [projects, setProjects] = useState<Project[] | null>(null);
	const [error, setError] = useState("");
	useDocumentTitle(m.projects_title());

	useEffect(() => {
		let active = true;
		api
			.listProjects()
			.then((ps) => active && setProjects(ps ?? []))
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
	}, []);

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
		</div>
	);
}
