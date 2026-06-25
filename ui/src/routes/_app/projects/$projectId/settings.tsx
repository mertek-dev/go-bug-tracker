import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft, Check, Copy } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Select } from "#/components/ui/select";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api, type Project, type Team } from "#/lib/api";
import { useAuth } from "#/stores/auth";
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
		<div className="px-6 py-8">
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

			<TeamSection project={project} onMoved={setProject} />
		</div>
	);
}

function TeamSection({
	project,
	onMoved,
}: {
	project: Project;
	onMoved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const [teams, setTeams] = useState<Team[]>([]);
	const [teamId, setTeamId] = useState(project.team_id);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");

	useEffect(() => {
		api
			.listTeams()
			.then((t) => setTeams(t ?? []))
			.catch(() => {});
	}, []);

	async function move() {
		setBusy(true);
		setMsg("");
		try {
			const updated = await api.updateProjectTeam(project.id, teamId);
			onMoved(updated);
			setMsg(m.project_team_moved());
		} finally {
			setBusy(false);
		}
	}

	const currentName =
		teams.find((t) => t.id === project.team_id)?.name ?? project.team_id;

	return (
		<section className="mt-8">
			<h2 className="font-medium text-sm">{m.project_team()}</h2>
			<p className="mt-1 text-muted text-sm">{m.project_team_desc()}</p>
			{isAdmin ? (
				<div className="mt-2 flex items-center gap-2">
					<Select
						aria-label={m.project_team()}
						className="max-w-xs"
						value={teamId}
						onChange={(e) => setTeamId(e.target.value)}
					>
						{teams.map((t) => (
							<option key={t.id} value={t.id}>
								{t.name}
							</option>
						))}
					</Select>
					<Button
						size="sm"
						disabled={busy || teamId === project.team_id}
						onClick={move}
					>
						{m.project_team_save()}
					</Button>
					{msg ? <span className="text-success text-sm">{msg}</span> : null}
				</div>
			) : (
				<Card className="mt-2 px-4 py-3 text-sm">{currentName}</Card>
			)}
		</section>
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
