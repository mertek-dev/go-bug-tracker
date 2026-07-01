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
import { type ComponentType, useEffect, useState } from "react";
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
	SidebarGroupLabel,
	SidebarHeader,
	SidebarMenu,
	SidebarMenuButton,
	SidebarMenuItem,
	useSidebar,
} from "#/components/ui/sidebar";
import {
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

	// Remember the last visited project so the sub-nav persists on non-project
	// routes (/settings, /dashboard) rather than vanishing when you leave it.
	const [last, setLast] = useState<LastProject | null>(() => getLastProject());
	useEffect(() => {
		if (!projectId) return;
		const next = { id: projectId, name: project?.name ?? projectId };
		setLastProject(next);
		setLast(next);
	}, [projectId, project?.name]);

	const navProjectId = projectId ?? last?.id;
	const navProjectName = projectId
		? (project?.name ?? last?.name ?? projectId)
		: (last?.name ?? last?.id);

	// Detail pages live on sibling paths (issue detail under /issues, the trace
	// waterfall under /traces), so match each item against the paths it owns.
	const pathname = useLocation({ select: (l) => l.pathname }).replace(
		/\/+$/,
		"",
	);
	const base = projectId ? `/projects/${projectId}` : "";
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
						<SidebarGroupLabel className="truncate">
							{navProjectName}
						</SidebarGroupLabel>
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
									label={m.issues_view_settings()}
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
