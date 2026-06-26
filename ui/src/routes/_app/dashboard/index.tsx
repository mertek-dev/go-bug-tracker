import { createFileRoute } from "@tanstack/react-router";
import { DashboardArea } from "#/components/dashboard/DashboardArea";

export const Route = createFileRoute("/_app/dashboard/")({
	component: GlobalDashboardPage,
});

function GlobalDashboardPage() {
	return <DashboardArea />;
}
