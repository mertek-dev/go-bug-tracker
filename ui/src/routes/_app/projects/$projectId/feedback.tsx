import { createFileRoute, Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { PageHeader } from "#/components/PageHeader";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Feedback } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/feedback")({
	component: FeedbackPage,
});

function FeedbackPage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const [items, setItems] = useState<Feedback[] | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.projectFeedback(projectId)
			.then((d) => active && setItems(d ?? []))
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		return () => {
			active = false;
		};
	}, [projectId]);

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				subtitle={m.feedback_subtitle()}
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name ?? projectId,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.nav_feedback() },
				]}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}
			{items === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : items.length === 0 ? (
				<div className="grid place-items-center rounded-xl border border-border bg-card px-6 py-16 text-center shadow-sm">
					<h2 className="font-medium">{m.feedback_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted-foreground text-sm">
						{m.feedback_empty_desc()}
					</p>
				</div>
			) : (
				<div className="max-w-2xl space-y-2">
					{items.map((f) => (
						<Card key={f.id} className="p-3 text-sm">
							<div className="flex items-baseline gap-2">
								<span className="font-medium text-foreground">
									{f.name || m.feedback_anonymous()}
								</span>
								{f.email ? (
									<span className="truncate text-muted-foreground text-xs">
										{f.email}
									</span>
								) : null}
								<span className="ml-auto shrink-0 text-muted-foreground text-xs">
									{relativeTime(f.created_at)}
								</span>
							</div>
							<p className="mt-1 whitespace-pre-wrap break-words text-foreground/90">
								{f.comments}
							</p>
							{f.issue_id ? (
								<Link
									to="/projects/$projectId/issues/$issueId"
									params={{ projectId, issueId: f.issue_id }}
									className="mt-1.5 inline-block cursor-pointer font-mono text-primary text-xs hover:underline"
								>
									{f.issue_title || f.issue_id}
								</Link>
							) : null}
						</Card>
					))}
				</div>
			)}
		</div>
	);
}
