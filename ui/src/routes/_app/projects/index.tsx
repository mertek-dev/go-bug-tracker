import { createFileRoute, Link } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Project } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/")({
	component: ProjectsPage,
});

function ProjectsPage() {
	const [projects, setProjects] = useState<Project[] | null>(null);
	const [error, setError] = useState("");
	const [creating, setCreating] = useState(false);
	const [reloadKey, setReloadKey] = useState(0);

	// biome-ignore lint/correctness/useExhaustiveDependencies: reloadKey is an intentional manual refresh trigger
	useEffect(() => {
		let active = true;
		setError("");
		api
			.listProjects()
			.then((ps) => active && setProjects(ps ?? []))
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
	}, [reloadKey]);

	return (
		<div className="mx-auto max-w-3xl px-6 py-8">
			<header className="mb-6 flex items-center justify-between">
				<h1 className="font-semibold text-lg">{m.projects_title()}</h1>
				<Button size="sm" onClick={() => setCreating((v) => !v)}>
					<Plus className="size-4" />
					{m.projects_new()}
				</Button>
			</header>

			{creating ? (
				<CreateProject
					onCreated={() => {
						setCreating(false);
						setReloadKey((k) => k + 1);
					}}
				/>
			) : null}

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{projects === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : projects.length === 0 ? (
				<Card className="grid place-items-center px-6 py-16 text-center">
					<h2 className="font-medium">{m.projects_empty_title()}</h2>
					<p className="mt-1 max-w-xs text-muted text-sm">
						{m.projects_empty_desc()}
					</p>
				</Card>
			) : (
				<ul className="space-y-2">
					{projects.map((p) => (
						<li key={p.id}>
							<Link
								to="/projects/$projectId"
								params={{ projectId: p.id }}
								className="block cursor-pointer"
							>
								<Card className="flex items-center justify-between px-4 py-3 transition-colors hover:border-accent/50">
									<div className="min-w-0">
										<div className="truncate font-medium">{p.name}</div>
										<div className="text-muted text-xs">
											{p.platform || "—"}
										</div>
									</div>
									<div className="tabular text-muted text-sm">
										{m.projects_count_issues({ count: p.issue_count })}
									</div>
								</Card>
							</Link>
						</li>
					))}
				</ul>
			)}
		</div>
	);
}

function CreateProject({ onCreated }: { onCreated: () => void }) {
	const [name, setName] = useState("");
	const [platform, setPlatform] = useState("");
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			await api.createProject({ name, platform });
			onCreated();
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	return (
		<Card className="mb-4 p-4">
			<form onSubmit={onSubmit} className="space-y-3">
				<Field id="name" label={m.projects_name_label()}>
					<Input
						id="name"
						required
						value={name}
						onChange={(e) => setName(e.target.value)}
						placeholder={m.projects_name_placeholder()}
					/>
				</Field>
				<Field id="platform" label={m.projects_platform_label()}>
					<Input
						id="platform"
						value={platform}
						onChange={(e) => setPlatform(e.target.value)}
						placeholder={m.projects_platform_placeholder()}
					/>
				</Field>
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<div className="flex justify-end gap-2">
					<Button type="submit" size="sm" disabled={busy}>
						{m.common_create()}
					</Button>
				</div>
			</form>
		</Card>
	);
}
