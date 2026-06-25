import { createFileRoute, redirect } from "@tanstack/react-router";

// Replace (not push) so the bare /app entry doesn't trap the Back button in a
// redirect loop. See _app/settings/index.tsx.
export const Route = createFileRoute("/_app/")({
	beforeLoad: () => {
		throw redirect({ to: "/projects", replace: true });
	},
});
