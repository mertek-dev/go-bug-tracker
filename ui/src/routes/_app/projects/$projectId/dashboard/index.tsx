import { createFileRoute } from "@tanstack/react-router";
import { DashboardArea } from "#/components/dashboard/DashboardArea";

export const Route = createFileRoute("/_app/projects/$projectId/dashboard/")({
	component: DashboardPage,
});

function DashboardPage() {
	const { projectId } = Route.useParams();
	return <DashboardArea projectId={projectId} />;
}
