import { createFileRoute, Outlet, useNavigate } from "@tanstack/react-router";
import { useEffect } from "react";
import { AppShell } from "#/components/AppShell";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { useAuth } from "#/stores/auth";

export const Route = createFileRoute("/_app")({ component: AppLayout });

function AppLayout() {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const needsSetup = useAuth((s) => s.needsSetup);

	useEffect(() => {
		if (!user) navigate({ to: needsSetup ? "/setup" : "/login" });
	}, [user, needsSetup, navigate]);

	if (!user) return <FullscreenSpinner />;
	return (
		<AppShell>
			<Outlet />
		</AppShell>
	);
}
