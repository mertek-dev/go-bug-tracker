import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft, Check, Copy } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api, type Project } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/settings")({
	component: ProjectSettingsPage,
});

function ProjectSettingsPage() {
	const { projectId } = Route.useParams();
	const [project, setProject] = useState<Project | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.getProject(projectId)
			.then((p) => active && setProject(p))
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

	if (error) return <div className="px-6 py-8 text-error text-sm">{error}</div>;
	if (!project) return <FullscreenSpinner />;

	const dsn = project.keys?.[0]?.dsn ?? "";

	return (
		<div className="mx-auto max-w-3xl px-6 py-8">
			<Link
				to="/projects/$projectId"
				params={{ projectId }}
				className="mb-4 inline-flex cursor-pointer items-center gap-1 text-muted text-sm hover:text-fg"
			>
				<ArrowLeft className="size-4" />
				{m.issue_back()}
			</Link>

			<h1 className="font-semibold text-xl">{project.name}</h1>
			<p className="mt-1 text-muted text-sm">
				{project.platform || "—"} ·{" "}
				<span className="tabular">#{project.project_number}</span>
			</p>

			<section className="mt-8">
				<h2 className="font-medium text-sm">{m.project_dsn_title()}</h2>
				<p className="mt-1 text-muted text-sm">{m.project_dsn_desc()}</p>
				<CopyRow value={dsn} />
			</section>

			<section className="mt-8">
				<h2 className="font-medium text-sm">{m.project_snippet_title()}</h2>
				<p className="mt-1 text-muted text-sm">{m.project_snippet_desc()}</p>
				<pre className="mt-2 overflow-x-auto rounded-md border border-border bg-surface p-4 font-mono text-fg text-xs">
					{`Sentry.init({\n  dsn: "${dsn}",\n});`}
				</pre>
			</section>

			<section className="mt-8">
				<h2 className="font-medium text-sm">{m.project_settings_title()}</h2>
				<Card className="mt-2 flex items-center justify-between px-4 py-3">
					<span className="text-muted text-sm">
						{m.project_retention_label()}
					</span>
					<span className="tabular text-sm">
						{project.retention_max_events.toLocaleString()}
					</span>
				</Card>
			</section>
		</div>
	);
}

function CopyRow({ value }: { value: string }) {
	const [copied, setCopied] = useState(false);
	async function copy() {
		await navigator.clipboard.writeText(value);
		setCopied(true);
		setTimeout(() => setCopied(false), 1500);
	}
	return (
		<div className="mt-2 flex items-center gap-2">
			<code className="min-w-0 flex-1 truncate rounded-md border border-border bg-surface px-3 py-2 font-mono text-fg text-xs">
				{value}
			</code>
			<Button variant="secondary" size="sm" onClick={copy}>
				{copied ? (
					<>
						<Check className="size-4" />
						{m.common_copied()}
					</>
				) : (
					<>
						<Copy className="size-4" />
						{m.common_copy()}
					</>
				)}
			</Button>
		</div>
	);
}
