import { createRootRoute, Outlet } from "@tanstack/react-router";
import { useEffect } from "react";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { useAuth } from "#/stores/auth";
import "../styles.css";

export const Route = createRootRoute({ component: RootComponent });

function RootComponent() {
	const status = useAuth((s) => s.status);
	const bootstrap = useAuth((s) => s.bootstrap);

	useEffect(() => {
		void bootstrap();
	}, [bootstrap]);

	if (status === "loading") return <FullscreenSpinner />;
	return <Outlet />;
}
