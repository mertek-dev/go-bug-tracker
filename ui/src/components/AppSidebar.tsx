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
	FileCode2,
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
import { type ComponentType, useEffect, useState } from "react";
import { PlatformBadge } from "#/components/issue/PlatformBadge";
import { UserAvatar } from "#/components/UserAvatar";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import {
	Sidebar,
	SidebarContent,
	SidebarFooter,
	SidebarGroup,
	SidebarGroupContent,
	SidebarHeader,
	SidebarMenu,
	SidebarMenuButton,
	SidebarMenuItem,
	useSidebar,
} from "#/components/ui/sidebar";
import { Skeleton } from "#/components/ui/skeleton";
import { api, type Project } from "#/lib/api";
import {
	clearLastProject,
	getLastProject,
	type LastProject,
	setLastProject,
} from "#/lib/lastProject";
import { useProject } from "#/lib/useProject";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

type Icon = ComponentType<{ className?: string }>;

// The app's primary navigation, built on the shadcn Sidebar (collapsible to an
// icon rail on desktop, an off-canvas Sheet on mobile). Header = brand; content
// = global nav + the active/last project's sub-nav; footer = account menu.
export function AppSidebar() {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const logout = useAuth((s) => s.logout);
	const { isMobile, setOpenMobile } = useSidebar();
	// Available on any /projects/$projectId/* route; undefined elsewhere.
	const { projectId } = useParams({ strict: false }) as { projectId?: string };
	const project = useProject(projectId);
	const [projects, setProjects] = useState<Project[]>([]);

	// The project list powers the sidebar project switcher. Refetch when the
	// active project changes (e.g. after deleting one and landing on /projects)
	// so the switcher never keeps a stale/soft-deleted entry.
	// biome-ignore lint/correctness/useExhaustiveDependencies: projectId is a refetch trigger, not read
	useEffect(() => {
		let active = true;
		api
			.listProjects()
			.then((ps) => active && setProjects(ps ?? []))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [projectId]);

	// Remember the last visited project so the sub-nav persists on non-project
	// routes (/settings, /dashboard). Only cache it once the name is known — never
	// the raw id — so the switcher never flashes a ULID.
	const [last, setLast] = useState<LastProject | null>(() => getLastProject());
	useEffect(() => {
		if (!projectId || !project?.name) return;
		const next = { id: projectId, name: project.name };
		setLastProject(next);
		setLast(next);
	}, [projectId, project?.name]);

	// Forget the remembered project if it's no longer in the active list (e.g.
	// deleted), so its stale sub-nav doesn't linger on non-project routes.
	useEffect(() => {
		if (
			last &&
			projects.length > 0 &&
			!projects.some((p) => p.id === last.id)
		) {
			clearLastProject();
			setLast(null);
		}
	}, [projects, last]);

	const navProjectId = projectId ?? last?.id;
	const currentProject = projects.find((p) => p.id === navProjectId);
	const navPlatform = project?.platform ?? currentProject?.platform;
	// Best-known display name; undefined while a freshly-opened project's details
	// are still loading (→ the switcher renders a skeleton instead of the id).
	const navProjectName =
		project?.name ??
		currentProject?.name ??
		(navProjectId && navProjectId === last?.id ? last?.name : undefined);

	// Detail pages live on sibling paths (issue detail under /issues, the trace
	// waterfall under /traces), so match each item against the paths it owns.
	const pathname = useLocation({ select: (l) => l.pathname }).replace(
		/\/+$/,
		"",
	);
	// Use navProjectId (which includes the remembered `last` project), not
	// projectId: the sub-nav links point at navProjectId, so its active state must
	// too. Otherwise base collapses to "" on non-project routes and the project
	// "Settings" item wrongly matches the account /settings/* pages.
	const base = navProjectId ? `/projects/${navProjectId}` : "";
	const active = {
		dashboard: pathname === "/dashboard" || pathname.startsWith("/dashboard/"),
		projects: pathname === "/projects",
		overview: !!projectId && pathname.startsWith(`${base}/dashboard`),
		issues:
			!!projectId &&
			(pathname === base || pathname.startsWith(`${base}/issues`)),
		performance:
			pathname.startsWith(`${base}/performance`) ||
			pathname.startsWith(`${base}/traces`),
		profiling: pathname.startsWith(`${base}/profiling`),
		releases: pathname.startsWith(`${base}/releases`),
		sourcemaps: pathname.startsWith(`${base}/source-maps`),
		monitors: pathname.startsWith(`${base}/monitors`),
		alerts: pathname.startsWith(`${base}/alerts`),
		feedback: pathname.startsWith(`${base}/feedback`),
		settings: pathname.startsWith(`${base}/settings`),
		accountSettings: pathname.startsWith("/settings"),
	};

	// Close the mobile Sheet on navigation (tapping a link navigates).
	function onNavigate() {
		if (isMobile) setOpenMobile(false);
	}

	async function onLogout() {
		await logout();
		navigate({ to: "/login" });
	}

	const name = user?.display_name || user?.email || "?";

	return (
		<Sidebar collapsible="icon">
			<SidebarHeader>
				<SidebarMenu>
					<SidebarMenuItem>
						<SidebarMenuButton asChild size="lg" tooltip="Go Bug Tracker">
							<Link to="/dashboard" onClick={onNavigate}>
								<div className="flex aspect-square size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
									<Bug className="size-4" />
								</div>
								<div className="grid flex-1 text-left text-sm leading-tight">
									<span className="truncate font-semibold">Go Bug Tracker</span>
								</div>
							</Link>
						</SidebarMenuButton>
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarHeader>

			<SidebarContent>
				<SidebarGroup>
					<SidebarGroupContent>
						<SidebarMenu>
							<NavItem
								to="/dashboard"
								icon={LayoutDashboard}
								label={m.nav_dashboard()}
								active={active.dashboard}
								onNavigate={onNavigate}
							/>
							<NavItem
								to="/projects"
								icon={FolderKanban}
								label={m.nav_projects()}
								active={active.projects}
								onNavigate={onNavigate}
							/>
						</SidebarMenu>
					</SidebarGroupContent>
				</SidebarGroup>

				{navProjectId ? (
					<SidebarGroup>
						<div className="mb-2 group-data-[collapsible=icon]:hidden">
							<DropdownMenu>
								<DropdownMenuTrigger className="flex h-8 w-full cursor-pointer items-center gap-1.5 rounded-md border border-sidebar-border bg-sidebar px-2 text-left text-sidebar-foreground/80 text-xs outline-none hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring data-[state=open]:bg-sidebar-accent">
									{navPlatform ? (
										<PlatformBadge platform={navPlatform} size={14} />
									) : null}
									{navProjectName ? (
										<span className="min-w-0 flex-1 truncate font-medium">
											{navProjectName}
										</span>
									) : (
										<Skeleton className="h-3.5 min-w-0 flex-1" />
									)}
									<ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
								</DropdownMenuTrigger>
								<DropdownMenuContent
									align="start"
									className="max-h-72 w-56 overflow-auto"
								>
									<DropdownMenuLabel>{m.toolbar_project()}</DropdownMenuLabel>
									{projects.map((p) => (
										<DropdownMenuItem
											key={p.id}
											onSelect={() => {
												navigate({
													to: "/projects/$projectId",
													params: { projectId: p.id },
												});
												if (isMobile) setOpenMobile(false);
											}}
											className={
												p.id === navProjectId
													? "text-foreground"
													: "text-muted-foreground"
											}
										>
											<span className="flex w-4 justify-center">
												<PlatformBadge platform={p.platform} size={16} />
											</span>
											<span className="truncate">{p.name}</span>
										</DropdownMenuItem>
									))}
								</DropdownMenuContent>
							</DropdownMenu>
						</div>
						<SidebarGroupContent>
							<SidebarMenu>
								<NavItem
									to="/projects/$projectId/dashboard"
									params={{ projectId: navProjectId }}
									icon={LayoutDashboard}
									label={m.nav_overview()}
									active={active.overview}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId"
									params={{ projectId: navProjectId }}
									icon={Bug}
									label={m.issues_title()}
									active={active.issues}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/performance"
									params={{ projectId: navProjectId }}
									icon={Gauge}
									label={m.issues_view_performance()}
									active={active.performance}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/profiling"
									params={{ projectId: navProjectId }}
									icon={Flame}
									label={m.nav_profiling()}
									active={active.profiling}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/releases"
									params={{ projectId: navProjectId }}
									icon={Rocket}
									label={m.issues_view_releases()}
									active={active.releases}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/source-maps"
									params={{ projectId: navProjectId }}
									icon={FileCode2}
									label={m.nav_source_maps()}
									active={active.sourcemaps}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/monitors"
									params={{ projectId: navProjectId }}
									icon={Activity}
									label={m.issues_view_monitors()}
									active={active.monitors}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/alerts"
									params={{ projectId: navProjectId }}
									icon={Bell}
									label={m.nav_alerts()}
									active={active.alerts}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/feedback"
									params={{ projectId: navProjectId }}
									icon={MessageSquare}
									label={m.nav_feedback()}
									active={active.feedback}
									onNavigate={onNavigate}
								/>
								<NavItem
									to="/projects/$projectId/settings"
									params={{ projectId: navProjectId }}
									icon={SlidersHorizontal}
									label={m.nav_project_settings()}
									active={active.settings}
									onNavigate={onNavigate}
								/>
							</SidebarMenu>
						</SidebarGroupContent>
					</SidebarGroup>
				) : null}

				<SidebarGroup className="mt-auto">
					<SidebarGroupContent>
						<SidebarMenu>
							<NavItem
								to="/settings"
								icon={Settings}
								label={m.nav_settings()}
								active={active.accountSettings}
								onNavigate={onNavigate}
							/>
						</SidebarMenu>
					</SidebarGroupContent>
				</SidebarGroup>
			</SidebarContent>

			<SidebarFooter>
				<SidebarMenu>
					<SidebarMenuItem>
						<DropdownMenu>
							<DropdownMenuTrigger asChild>
								<SidebarMenuButton
									size="lg"
									className="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
								>
									<UserAvatar name={name} size={30} />
									<div className="grid flex-1 text-left text-sm leading-tight">
										{user?.display_name ? (
											<span className="truncate font-medium">
												{user.display_name}
											</span>
										) : null}
										<span className="truncate text-muted-foreground text-xs">
											{user?.email}
										</span>
									</div>
									<ChevronsUpDown className="ml-auto size-4" />
								</SidebarMenuButton>
							</DropdownMenuTrigger>
							<DropdownMenuContent
								className="w-(--radix-dropdown-menu-trigger-width) min-w-56"
								side={isMobile ? "bottom" : "right"}
								align="end"
								sideOffset={4}
							>
								<DropdownMenuLabel>{user?.email}</DropdownMenuLabel>
								<DropdownMenuSeparator />
								<DropdownMenuItem variant="danger" onSelect={onLogout}>
									<LogOut className="size-4" />
									{m.nav_logout()}
								</DropdownMenuItem>
							</DropdownMenuContent>
						</DropdownMenu>
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarFooter>
		</Sidebar>
	);
}

function NavItem({
	to,
	params,
	icon: Icon,
	label,
	active,
	onNavigate,
}: {
	to: LinkProps["to"];
	params?: LinkProps["params"];
	icon: Icon;
	label: string;
	active?: boolean;
	onNavigate: () => void;
}) {
	return (
		<SidebarMenuItem>
			<SidebarMenuButton asChild isActive={active} tooltip={label}>
				<Link to={to} params={params} onClick={onNavigate}>
					<Icon className="size-4" />
					<span>{label}</span>
				</Link>
			</SidebarMenuButton>
		</SidebarMenuItem>
	);
}
