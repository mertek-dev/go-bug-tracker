import { Link, useNavigate } from "@tanstack/react-router";
import { Bug, FolderKanban, LogOut, Settings } from "lucide-react";
import type { ReactNode } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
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

	return (
		<div className="grid h-screen grid-cols-[220px_1fr] overflow-hidden">
			<aside className="flex flex-col overflow-y-auto border-border border-r bg-surface">
				<div className="flex h-14 items-center gap-2 border-border border-b px-4">
					<div className="grid size-7 place-items-center rounded-md bg-accent-soft text-accent">
						<Bug className="size-4" />
					</div>
					<span className="font-semibold">{m.app_name()}</span>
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
				<div className="border-border border-t p-3">
					<div className="mb-2 flex items-center gap-2">
						<UserAvatar
							name={user?.display_name || user?.email || "?"}
							size={26}
						/>
						<div className="min-w-0">
							{user?.display_name ? (
								<div className="truncate text-sm">{user.display_name}</div>
							) : null}
							<div className="truncate text-muted text-xs">{user?.email}</div>
						</div>
					</div>
					<Button
						variant="ghost"
						size="sm"
						className="w-full justify-start"
						onClick={onLogout}
					>
						<LogOut className="size-4" />
						{m.nav_logout()}
					</Button>
				</div>
			</aside>
			<main className="min-w-0 overflow-y-auto">{children}</main>
		</div>
	);
}
