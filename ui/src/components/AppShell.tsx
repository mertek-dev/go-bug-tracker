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
	X,
} from "lucide-react";
import { type ComponentType, type ReactNode, useEffect, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
import { Drawer, DrawerContent, DrawerTitle } from "#/components/ui/drawer";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { Tooltip } from "#/components/ui/tooltip";
import { cn } from "#/lib/cn";
import {
	getLastProject,
	type LastProject,
	setLastProject,
} from "#/lib/lastProject";
import { useMediaQuery } from "#/lib/useMediaQuery";
import { useProject } from "#/lib/useProject";
import { useAuth } from "#/stores/auth";
import { useNav } from "#/stores/nav";
import { m } from "#/translate/messages.js";

export function AppShell({ children }: { children: ReactNode }) {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const logout = useAuth((s) => s.logout);
	// Available on any /projects/$projectId/* route; undefined elsewhere.
	const { projectId } = useParams({ strict: false }) as { projectId?: string };
	const project = useProject(projectId);

	// The nav is an inline, collapsible column on desktop and an off-canvas Drawer
	// on mobile. State is shared (via the nav store) so the per-page Breadcrumbs
	// can host the open/expand trigger — no separate top bar. The desktop collapsed
	// choice persists; the mobile Drawer always starts closed.
	const isDesktop = useMediaQuery("(min-width: 1024px)");
	const collapsed = useNav((s) => s.collapsed);
	const mobileOpen = useNav((s) => s.mobileOpen);
	const setMobileOpen = useNav((s) => s.setMobileOpen);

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

	// Close the mobile Drawer whenever the route changes (tapping a link navigates).
	// biome-ignore lint/correctness/useExhaustiveDependencies: close on navigation
	useEffect(() => {
		setMobileOpen(false);
	}, [pathname]);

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

	// The nav column contents, shared by the desktop column and the mobile Drawer.
	// The header carries the account menu plus a collapse/close control.
	const navBody = (
		<>
			<div className="flex items-center gap-1 border-border border-b p-2">
				<DropdownMenu>
					<DropdownMenuTrigger className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-left outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring/60">
						<UserAvatar name={name} size={30} />
						<div className="min-w-0 flex-1">
							{user?.display_name ? (
								<div className="truncate font-medium text-sm">
									{user.display_name}
								</div>
							) : null}
							<div className="truncate text-muted-foreground text-xs">
								{user?.email}
							</div>
						</div>
						<ChevronsUpDown className="size-4 shrink-0 text-muted-foreground" />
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
				{/* Mobile only: closes the Drawer. On desktop the collapse/expand
				    control lives at the start of the page Breadcrumbs. */}
				{!isDesktop ? (
					<Tooltip content={m.common_close()}>
						<Button
							variant="ghost"
							size="icon-sm"
							aria-label={m.common_close()}
							className="shrink-0"
							onClick={() => setMobileOpen(false)}
						>
							<X className="size-4" />
						</Button>
					</Tooltip>
				) : null}
			</div>
			<nav className="flex-1 space-y-1 overflow-y-auto p-2">
				<NavLink
					to="/dashboard"
					icon={LayoutDashboard}
					label={m.nav_dashboard()}
				/>
				<NavLink to="/projects" icon={FolderKanban} label={m.nav_projects()} />

				{navProjectId ? (
					<div className="mt-1 ml-3 space-y-0.5 border-border border-l pl-2">
						<div className="truncate px-3 py-1 font-medium text-[10px] text-muted-foreground uppercase tracking-wide">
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
		</>
	);

	return (
		<div className="flex h-screen overflow-hidden">
			{isDesktop ? (
				<aside
					className={cn(
						"shrink-0 overflow-hidden bg-card transition-[width] duration-300 ease-in-out",
						collapsed ? "w-0" : "w-[220px] border-border border-r",
					)}
					aria-hidden={collapsed}
				>
					<div className="flex h-full w-[220px] flex-col">{navBody}</div>
				</aside>
			) : (
				<Drawer direction="left" open={mobileOpen} onOpenChange={setMobileOpen}>
					<DrawerContent className="bg-card p-0">
						<DrawerTitle className="sr-only">{m.nav_menu()}</DrawerTitle>
						<div className="flex h-full flex-col">{navBody}</div>
					</DrawerContent>
				</Drawer>
			)}

			{/* No top bar: the open/expand trigger lives at the start of each page's
			    Breadcrumbs (see Breadcrumbs.tsx), so the content isn't pushed down. */}
			<main className="min-w-0 flex-1 overflow-y-auto pb-16">{children}</main>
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
			className="flex cursor-pointer items-center gap-2 rounded-md px-3 py-2 text-muted-foreground text-sm hover:bg-accent hover:text-foreground [&.active]:bg-accent [&.active]:text-foreground"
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
				"flex cursor-pointer items-center gap-2 rounded-md px-3 py-1.5 text-muted-foreground text-sm hover:bg-accent hover:text-foreground",
				active && "bg-accent text-foreground",
			)}
		>
			<Icon className="size-3.5" />
			{label}
		</Link>
	);
}
