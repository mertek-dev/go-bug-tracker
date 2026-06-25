import { createFileRoute } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Team } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/teams")({
	component: TeamsPage,
});

function TeamsPage() {
	const [teams, setTeams] = useState<Team[] | null>(null);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState("");
	const [editing, setEditing] = useState<string | null>(null);
	const [editName, setEditName] = useState("");
	const [name, setName] = useState("");
	const [creating, setCreating] = useState(false);

	async function reload() {
		setTeams((await api.listTeams()) ?? []);
	}

	// biome-ignore lint/correctness/useExhaustiveDependencies: reload is stable; load once on mount
	useEffect(() => {
		reload().catch((e) =>
			setError(e instanceof ApiError ? e.message : m.common_error_network()),
		);
	}, []);

	async function act(key: string, fn: () => Promise<unknown>) {
		setBusy(key);
		setError("");
		try {
			await fn();
			await reload();
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy("");
		}
	}

	async function create(e: FormEvent) {
		e.preventDefault();
		if (!name.trim()) return;
		setCreating(true);
		setError("");
		try {
			await api.createTeam({ name });
			setName("");
			await reload();
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setCreating(false);
		}
	}

	function startEdit(t: Team) {
		setEditing(t.id);
		setEditName(t.name);
	}

	async function saveEdit(id: string) {
		await act(id, () => api.updateTeam(id, { name: editName }));
		setEditing(null);
	}

	if (teams === null) {
		return (
			<div className="grid place-items-center py-16">
				<Spinner />
			</div>
		);
	}

	return (
		<div className="max-w-2xl space-y-6">
			{error ? <p className="text-error text-sm">{error}</p> : null}

			<Card className="p-5">
				<h2 className="font-medium">{m.teams_title()}</h2>
				<p className="mt-0.5 mb-4 text-muted text-sm">{m.teams_desc()}</p>
				<ul className="divide-y divide-border">
					{teams.map((t) => (
						<li key={t.id} className="flex items-center gap-3 py-3">
							{editing === t.id ? (
								<>
									<Input
										value={editName}
										onChange={(e) => setEditName(e.target.value)}
										className="max-w-xs"
									/>
									<Button
										size="sm"
										disabled={busy === t.id}
										onClick={() => saveEdit(t.id)}
									>
										{m.teams_save()}
									</Button>
									<Button
										variant="ghost"
										size="sm"
										onClick={() => setEditing(null)}
									>
										{m.teams_cancel()}
									</Button>
								</>
							) : (
								<>
									<div className="min-w-0 flex-1">
										<div className="truncate font-medium text-sm">{t.name}</div>
										<div className="truncate text-muted text-xs">
											{t.slug} ·{" "}
											{m.teams_projects_count({ count: t.project_count ?? 0 })}
										</div>
									</div>
									<Button
										variant="ghost"
										size="sm"
										onClick={() => startEdit(t)}
									>
										{m.teams_rename()}
									</Button>
									<Button
										variant="ghost"
										size="sm"
										disabled={busy === t.id}
										onClick={() => {
											if (confirm(m.teams_confirm_delete()))
												act(t.id, () => api.deleteTeam(t.id));
										}}
									>
										{m.teams_delete()}
									</Button>
								</>
							)}
						</li>
					))}
				</ul>
			</Card>

			<Card className="p-5">
				<h2 className="font-medium">{m.teams_create_title()}</h2>
				<form onSubmit={create} className="mt-3 flex items-end gap-3">
					<Field id="team_name" label={m.teams_name()}>
						<Input
							id="team_name"
							value={name}
							onChange={(e) => setName(e.target.value)}
							className="w-64"
						/>
					</Field>
					<Button type="submit" disabled={creating}>
						{m.teams_create_button()}
					</Button>
				</form>
			</Card>
		</div>
	);
}
