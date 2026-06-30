import {
	Link,
	type LinkProps,
	useLocation,
	useNavigate,
	useParams,
} from "@tanstack/react-router";
import {
	Activity,
	Bell,
	Bug,
	ChevronsUpDown,
	Flame,
	FolderKanban,
	Gauge,
	LayoutDashboard,
	LogOut,
	MessageSquare,
	Rocket,
	Settings,
	SlidersHorizontal,
} from "lucide-react";
import { type ComponentType, type ReactNode, useEffect, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { cn } from "#/lib/cn";
import {
	getLastProject,
	type LastProject,
	setLastProject,
} from "#/lib/lastProject";
import { useProject } from "#/lib/useProject";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export function AppShell({ children }: { children: ReactNode }) {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const logout = useAuth((s) => s.logout);
	// Available on any /projects/$projectId/* route; undefined elsewhere.
	const { projectId } = useParams({ strict: false }) as { projectId?: string };
	const project = useProject(projectId);

	// Remember the last visited project so the sub-nav persists on non-project
	// routes (/settings, /dashboard, …) instead of vanishing the moment you
	// leave the project.
	const [last, setLast] = useState<LastProject | null>(() => getLastProject());
	useEffect(() => {
		if (!projectId) return;
		const next = { id: projectId, name: project?.name ?? projectId };
		setLastProject(next);
		setLast(next);
	}, [projectId, project?.name]);

	// The project the sidebar renders sub-nav for: the live one if on a project
	// route, otherwise the remembered one.
	const navProjectId = projectId ?? last?.id;
	const navProjectName = projectId
		? (project?.name ?? last?.name ?? projectId)
		: (last?.name ?? last?.id);

	// Sub-nav highlighting: detail pages live on sibling paths (issue detail under
	// /issues, the trace waterfall under /traces) so a plain prefix/exact match on
	// the nav target misses them. Match each item against the paths it owns.
	const pathname = useLocation({ select: (l) => l.pathname }).replace(
		/\/+$/,
		"",
	);
	const base = projectId ? `/projects/${projectId}` : "";
	const active = {
		overview: !!projectId && pathname.startsWith(`${base}/dashboard`),
		// Issues lives at the project root; its details live under /issues.
		issues:
			!!projectId &&
			(pathname === base || pathname.startsWith(`${base}/issues`)),
		// Traces are part of the performance experience.
		performance:
			pathname.startsWith(`${base}/performance`) ||
			pathname.startsWith(`${base}/traces`),
		profiling: pathname.startsWith(`${base}/profiling`),
		releases: pathname.startsWith(`${base}/releases`),
		monitors: pathname.startsWith(`${base}/monitors`),
		alerts: pathname.startsWith(`${base}/alerts`),
		feedback: pathname.startsWith(`${base}/feedback`),
		settings: pathname.startsWith(`${base}/settings`),
	};

	async function onLogout() {
		await logout();
		navigate({ to: "/login" });
	}

	const name = user?.display_name || user?.email || "?";

	return (
		<div className="grid h-screen grid-cols-[220px_1fr] overflow-hidden">
			<aside className="flex flex-col overflow-y-auto border-border border-r bg-surface">
				<div className="border-border border-b p-2">
					<DropdownMenu>
						<DropdownMenuTrigger className="flex w-full cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-left outline-none hover:bg-elevated focus-visible:ring-2 focus-visible:ring-accent/60">
							<UserAvatar name={name} size={30} />
							<div className="min-w-0 flex-1">
								{user?.display_name ? (
									<div className="truncate font-medium text-sm">
										{user.display_name}
									</div>
								) : null}
								<div className="truncate text-muted text-xs">{user?.email}</div>
							</div>
							<ChevronsUpDown className="size-4 shrink-0 text-muted" />
						</DropdownMenuTrigger>
						<DropdownMenuContent className="w-[204px]">
							<DropdownMenuLabel>{user?.email}</DropdownMenuLabel>
							<DropdownMenuSeparator />
							<DropdownMenuItem variant="danger" onSelect={onLogout}>
								<LogOut className="size-4" />
								{m.nav_logout()}
							</DropdownMenuItem>
						</DropdownMenuContent>
					</DropdownMenu>
				</div>
				<nav className="flex-1 space-y-1 p-2">
					<NavLink
						to="/dashboard"
						icon={LayoutDashboard}
						label={m.nav_dashboard()}
					/>
					<NavLink
						to="/projects"
						icon={FolderKanban}
						label={m.nav_projects()}
					/>

					{navProjectId ? (
						<div className="mt-1 ml-3 space-y-0.5 border-border border-l pl-2">
							<div className="truncate px-3 py-1 font-medium text-[10px] text-muted uppercase tracking-wide">
								{navProjectName}
							</div>
							<SubLink
								to="/projects/$projectId/dashboard"
								params={{ projectId: navProjectId }}
								active={active.overview}
								icon={LayoutDashboard}
								label={m.nav_overview()}
							/>
							<SubLink
								to="/projects/$projectId"
								params={{ projectId: navProjectId }}
								active={active.issues}
								icon={Bug}
								label={m.issues_title()}
							/>
							<SubLink
								to="/projects/$projectId/performance"
								params={{ projectId: navProjectId }}
								active={active.performance}
								icon={Gauge}
								label={m.issues_view_performance()}
							/>
							<SubLink
								to="/projects/$projectId/profiling"
								params={{ projectId: navProjectId }}
								active={active.profiling}
								icon={Flame}
								label={m.nav_profiling()}
							/>
							<SubLink
								to="/projects/$projectId/releases"
								params={{ projectId: navProjectId }}
								active={active.releases}
								icon={Rocket}
								label={m.issues_view_releases()}
							/>
							<SubLink
								to="/projects/$projectId/monitors"
								params={{ projectId: navProjectId }}
								active={active.monitors}
								icon={Activity}
								label={m.issues_view_monitors()}
							/>
							<SubLink
								to="/projects/$projectId/alerts"
								params={{ projectId: navProjectId }}
								active={active.alerts}
								icon={Bell}
								label={m.nav_alerts()}
							/>
							<SubLink
								to="/projects/$projectId/feedback"
								params={{ projectId: navProjectId }}
								active={active.feedback}
								icon={MessageSquare}
								label={m.nav_feedback()}
							/>
							<SubLink
								to="/projects/$projectId/settings"
								params={{ projectId: navProjectId }}
								active={active.settings}
								icon={SlidersHorizontal}
								label={m.issues_view_settings()}
							/>
						</div>
					) : null}

					<NavLink to="/settings" icon={Settings} label={m.nav_settings()} />
				</nav>
			</aside>
			<main className="min-w-0 overflow-y-auto pb-16">{children}</main>
		</div>
	);
}

type Icon = ComponentType<{ className?: string }>;

function NavLink({
	to,
	icon: Icon,
	label,
}: {
	to: LinkProps["to"];
	icon: Icon;
	label: string;
}) {
	return (
		<Link
			to={to}
			className="flex cursor-pointer items-center gap-2 rounded-md px-3 py-2 text-muted text-sm hover:bg-elevated hover:text-fg [&.active]:bg-elevated [&.active]:text-fg"
		>
			<Icon className="size-4" />
			{label}
		</Link>
	);
}

function SubLink({
	to,
	params,
	icon: Icon,
	label,
	active,
}: {
	to: LinkProps["to"];
	params: LinkProps["params"];
	icon: Icon;
	label: string;
	// Active is computed by the parent (detail pages live on sibling paths), so
	// we drive styling off it rather than the router's built-in match.
	active?: boolean;
}) {
	return (
		<Link
			to={to}
			params={params}
			className={cn(
				"flex cursor-pointer items-center gap-2 rounded-md px-3 py-1.5 text-muted text-sm hover:bg-elevated hover:text-fg",
				active && "bg-elevated text-fg",
			)}
		>
			<Icon className="size-3.5" />
			{label}
		</Link>
	);
}
