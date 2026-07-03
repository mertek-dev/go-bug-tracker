import { createFileRoute, Link, Outlet } from "@tanstack/react-router";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings")({
	component: SettingsLayout,
});

const tabClass =
	"shrink-0 cursor-pointer whitespace-nowrap border-b-2 px-3 py-2 font-medium text-sm transition-colors";

function SettingsTab({ to, label }: { to: string; label: string }) {
	return (
		<Link
			to={to}
			className={tabClass}
			activeProps={{ className: "border-primary text-foreground" }}
			inactiveProps={{
				className:
					"border-transparent text-muted-foreground hover:text-foreground",
			}}
		>
			{label}
		</Link>
	);
}

function SettingsLayout() {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	useDocumentTitle(m.settings_title());
	return (
		<div className="p-3 sm:p-4">
			<Breadcrumbs items={[{ label: m.settings_title() }]} />
			<nav className="-mx-3 sm:-mx-4 mb-6 flex gap-1 overflow-x-auto border-border border-b px-3 sm:px-4 [-ms-overflow-style:none] [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
				<SettingsTab to="/settings/profile" label={m.settings_nav_profile()} />
				<SettingsTab
					to="/settings/security"
					label={m.settings_nav_security()}
				/>
				<SettingsTab to="/settings/tokens" label={m.settings_nav_tokens()} />
				{isAdmin ? (
					<>
						<SettingsTab
							to="/settings/org-tokens"
							label={m.settings_nav_org_tokens()}
						/>
						<SettingsTab
							to="/settings/members"
							label={m.settings_nav_members()}
						/>
						<SettingsTab to="/settings/teams" label={m.settings_nav_teams()} />
						<SettingsTab
							to="/settings/organization"
							label={m.settings_nav_org()}
						/>
						<SettingsTab to="/settings/audit" label={m.settings_nav_audit()} />
					</>
				) : null}
			</nav>
			<Outlet />
		</div>
	);
}
