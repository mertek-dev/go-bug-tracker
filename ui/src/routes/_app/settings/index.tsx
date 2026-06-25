import { createFileRoute, redirect } from "@tanstack/react-router";

// Redirect in beforeLoad (not a rendered <Navigate>) with replace: true so the
// bare /settings entry never lands in history — otherwise Back returns to
// /settings, which re-redirects forward, trapping navigation.
export const Route = createFileRoute("/_app/settings/")({
	beforeLoad: () => {
		throw redirect({ to: "/settings/profile", replace: true });
	},
});
