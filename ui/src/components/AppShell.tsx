import { Link, useNavigate } from "@tanstack/react-router";
import { ChevronsUpDown, FolderKanban, LogOut, Settings } from "lucide-react";
import type { ReactNode } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export function AppShell({ children }: { children: ReactNode }) {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const logout = useAuth((s) => s.logout);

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
					<Link
						to="/projects"
						className="flex cursor-pointer items-center gap-2 rounded-md px-3 py-2 text-muted text-sm hover:bg-elevated hover:text-fg [&.active]:bg-elevated [&.active]:text-fg"
					>
						<FolderKanban className="size-4" />
						{m.nav_projects()}
					</Link>
					<Link
						to="/settings"
						className="flex cursor-pointer items-center gap-2 rounded-md px-3 py-2 text-muted text-sm hover:bg-elevated hover:text-fg [&.active]:bg-elevated [&.active]:text-fg"
					>
						<Settings className="size-4" />
						{m.nav_settings()}
					</Link>
				</nav>
			</aside>
			<main className="min-w-0 overflow-y-auto">{children}</main>
		</div>
	);
}
