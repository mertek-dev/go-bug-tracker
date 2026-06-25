import {
	Link,
	type LinkProps,
	useNavigate,
	useParams,
} from "@tanstack/react-router";
import {
	Bug,
	ChevronsUpDown,
	Flame,
	FolderKanban,
	Gauge,
	LogOut,
	Rocket,
	Settings,
	SlidersHorizontal,
} from "lucide-react";
import type { ComponentType, ReactNode } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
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
						to="/projects"
						icon={FolderKanban}
						label={m.nav_projects()}
					/>

					{projectId ? (
						<div className="mt-1 ml-3 space-y-0.5 border-border border-l pl-2">
							<div className="truncate px-3 py-1 font-medium text-[10px] text-muted uppercase tracking-wide">
								{project?.name ?? projectId}
							</div>
							<SubLink
								to="/projects/$projectId"
								params={{ projectId }}
								exact
								icon={Bug}
								label={m.issues_title()}
							/>
							<SubLink
								to="/projects/$projectId/performance"
								params={{ projectId }}
								icon={Gauge}
								label={m.issues_view_performance()}
							/>
							<SubLink
								to="/projects/$projectId/profiling"
								params={{ projectId }}
								icon={Flame}
								label={m.nav_profiling()}
							/>
							<SubLink
								to="/projects/$projectId/releases"
								params={{ projectId }}
								icon={Rocket}
								label={m.issues_view_releases()}
							/>
							<SubLink
								to="/projects/$projectId/settings"
								params={{ projectId }}
								icon={SlidersHorizontal}
								label={m.issues_view_settings()}
							/>
						</div>
					) : null}

					<NavLink to="/settings" icon={Settings} label={m.nav_settings()} />
				</nav>
			</aside>
			<main className="min-w-0 overflow-y-auto">{children}</main>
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
	exact,
}: {
	to: LinkProps["to"];
	params: LinkProps["params"];
	icon: Icon;
	label: string;
	exact?: boolean;
}) {
	return (
		<Link
			to={to}
			params={params}
			activeOptions={exact ? { exact: true } : undefined}
			className="flex cursor-pointer items-center gap-2 rounded-md px-3 py-1.5 text-muted text-sm hover:bg-elevated hover:text-fg [&.active]:bg-elevated [&.active]:text-fg"
		>
			<Icon className="size-3.5" />
			{label}
		</Link>
	);
}
