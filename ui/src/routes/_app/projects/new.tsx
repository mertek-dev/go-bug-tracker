import { SiDiscord } from "@icons-pack/react-simple-icons";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { ArrowLeft, Plus, Slack } from "lucide-react";
import { type FormEvent, useEffect, useMemo, useState } from "react";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Label } from "#/components/ui/label";
import { Select } from "#/components/ui/select";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Team } from "#/lib/api";
import { cn } from "#/lib/cn";
import {
	PLATFORM_TABS,
	type PlatformTab,
	platformsForTab,
} from "#/lib/platforms";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/new")({
	component: NewProjectPage,
});

const slugify = (s: string) =>
	s
		.toLowerCase()
		.trim()
		.replace(/[^a-z0-9]+/g, "-")
		.replace(/^-+|-+$/g, "");

function NewProjectPage() {
	const navigate = useNavigate();

	// platform
	const [tab, setTab] = useState<PlatformTab>("popular");
	const [search, setSearch] = useState("");
	const [platform, setPlatform] = useState("");

	// details
	const [name, setName] = useState("");
	const [slug, setSlug] = useState("");
	const [slugEdited, setSlugEdited] = useState(false);

	// teams
	const [teams, setTeams] = useState<Team[]>([]);
	const [teamId, setTeamId] = useState("");
	const [teamReload, setTeamReload] = useState(0);
	const [showNewTeam, setShowNewTeam] = useState(false);
	const [newTeamName, setNewTeamName] = useState("");

	// alerts (non-persisting placeholders — wired up in Phase 10). Mirrors Sentry's
	// "Set your alert frequency" step.
	const [alertFreq, setAlertFreq] = useState<"high" | "threshold" | "later">(
		"high",
	);
	const [thCount, setThCount] = useState(10);
	const [thMetric, setThMetric] = useState<"occurrences" | "users">(
		"occurrences",
	);
	const [thInterval, setThInterval] = useState("1m");
	const [notifyEmail, setNotifyEmail] = useState(true);

	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	// biome-ignore lint/correctness/useExhaustiveDependencies: teamReload is a manual refresh trigger
	useEffect(() => {
		let active = true;
		api
			.listTeams()
			.then((ts) => {
				if (!active) return;
				const list = ts ?? [];
				setTeams(list);
				setTeamId(
					(cur) =>
						cur ||
						list.find((t) => t.slug === "default")?.id ||
						list[0]?.id ||
						"",
				);
			})
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [teamReload]);

	const platforms = useMemo(() => {
		const base = platformsForTab(tab);
		const q = search.trim().toLowerCase();
		return q ? base.filter((p) => p.name.toLowerCase().includes(q)) : base;
	}, [tab, search]);

	function onNameChange(v: string) {
		setName(v);
		if (!slugEdited) setSlug(slugify(v));
	}

	async function createTeam() {
		const nm = newTeamName.trim();
		if (!nm) return;
		try {
			const t = await api.createTeam({ name: nm });
			setNewTeamName("");
			setShowNewTeam(false);
			setTeamId(t.id);
			setTeamReload((k) => k + 1);
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		}
	}

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		if (!platform) {
			setError(m.np_select_platform_first());
			return;
		}
		setBusy(true);
		setError("");
		try {
			const p = await api.createProject({
				name,
				platform,
				slug,
				team_id: teamId,
			});
			navigate({ to: "/projects/$projectId", params: { projectId: p.id } });
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	return (
		<div className="mx-auto max-w-3xl px-6 py-8">
			<button
				type="button"
				onClick={() => navigate({ to: "/projects" })}
				className="mb-4 inline-flex cursor-pointer items-center gap-1 text-muted text-sm hover:text-fg"
			>
				<ArrowLeft className="size-4" />
				{m.project_back()}
			</button>

			<h1 className="font-semibold text-xl">{m.new_project_title()}</h1>
			<p className="mt-1 text-muted text-sm">{m.new_project_subtitle()}</p>

			<form onSubmit={onSubmit} className="mt-8 space-y-8">
				{/* Platform */}
				<section>
					<Label>{m.np_platform_label()}</Label>
					<p className="mt-0.5 text-muted text-xs">{m.np_platform_hint()}</p>

					<div className="mt-3 flex items-center gap-2">
						<div className="flex flex-wrap gap-1">
							{PLATFORM_TABS.map((t) => (
								<button
									key={t.key}
									type="button"
									onClick={() => setTab(t.key)}
									className={cn(
										"cursor-pointer rounded-md px-3 py-1.5 font-medium text-sm transition-colors",
										tab === t.key
											? "bg-elevated text-fg"
											: "text-muted hover:bg-elevated/60 hover:text-fg",
									)}
								>
									{t.label}
								</button>
							))}
						</div>
						<Input
							value={search}
							onChange={(e) => setSearch(e.target.value)}
							placeholder={m.np_search_placeholder()}
							className="ml-auto max-w-48"
						/>
					</div>

					<div className="mt-3 grid max-h-80 grid-cols-2 gap-2 overflow-y-auto sm:grid-cols-3 md:grid-cols-4">
						{platforms.map((p) => {
							const Icon = p.Icon;
							const selected = platform === p.id;
							return (
								<button
									key={p.id}
									type="button"
									data-platform={p.id}
									onClick={() => setPlatform(p.id)}
									aria-pressed={selected}
									className={cn(
										"flex cursor-pointer items-center gap-2.5 rounded-lg border px-3 py-2.5 text-left transition-colors",
										selected
											? "border-accent bg-accent-soft"
											: "border-border bg-surface hover:border-accent/40",
									)}
								>
									<Icon
										size={22}
										color={p.mono ? "currentColor" : "default"}
										className="shrink-0 text-fg"
									/>
									<span className="truncate text-sm">{p.name}</span>
								</button>
							);
						})}
					</div>
				</section>

				{/* Details */}
				<section className="space-y-4">
					<Label>{m.np_details_label()}</Label>
					<Field id="name" label={m.np_name_label()} required>
						<Input
							id="name"
							required
							value={name}
							onChange={(e) => onNameChange(e.target.value)}
							placeholder={m.projects_name_placeholder()}
						/>
					</Field>
					<Field id="slug" label={m.np_slug_label()} hint={m.np_slug_hint()}>
						<Input
							id="slug"
							value={slug}
							onChange={(e) => {
								setSlugEdited(true);
								setSlug(slugify(e.target.value));
							}}
						/>
					</Field>
					<Field id="team" label={m.np_team_label()}>
						<div className="flex items-center gap-2">
							<Select
								id="team"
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
								variant="secondary"
								size="sm"
								className="shrink-0"
								onClick={() => setShowNewTeam((v) => !v)}
							>
								<Plus className="size-4" />
								{m.np_team_new()}
							</Button>
						</div>
					</Field>
					{showNewTeam ? (
						<div className="flex items-center gap-2">
							<Input
								value={newTeamName}
								onChange={(e) => setNewTeamName(e.target.value)}
								placeholder={m.np_team_name_placeholder()}
							/>
							<Button
								variant="secondary"
								size="sm"
								className="shrink-0"
								onClick={createTeam}
							>
								{m.common_create()}
							</Button>
						</div>
					) : null}
				</section>

				{/* Alerts (preview only) — mirrors Sentry's "Set your alert frequency" */}
				<section className="space-y-4">
					<div>
						<Label>{m.np_alerts_label()}</Label>
						<p className="mt-0.5 text-muted text-xs">{m.np_alerts_hint()}</p>
					</div>

					<fieldset className="space-y-3">
						<legend className="mb-1 font-medium text-sm">
							{m.np_alert_freq_title()}
						</legend>

						<label className="flex cursor-pointer items-center gap-2 text-sm">
							<input
								type="radio"
								name="alertfreq"
								checked={alertFreq === "high"}
								onChange={() => setAlertFreq("high")}
								className="size-4 accent-accent"
							/>
							{m.np_alert_high()}
						</label>

						<div className="flex flex-wrap items-center gap-2 text-sm">
							<input
								id="freq-threshold"
								type="radio"
								name="alertfreq"
								checked={alertFreq === "threshold"}
								onChange={() => setAlertFreq("threshold")}
								className="size-4 cursor-pointer accent-accent"
							/>
							<label htmlFor="freq-threshold" className="cursor-pointer">
								{m.np_alert_threshold_pre()}
							</label>
							<Input
								type="number"
								min={1}
								value={thCount}
								onFocus={() => setAlertFreq("threshold")}
								onChange={(e) => setThCount(Number(e.target.value))}
								className="w-16"
							/>
							<Select
								value={thMetric}
								onFocus={() => setAlertFreq("threshold")}
								onChange={(e) =>
									setThMetric(e.target.value as "occurrences" | "users")
								}
								className="w-auto"
							>
								<option value="occurrences">
									{m.np_alert_metric_occurrences()}
								</option>
								<option value="users">{m.np_alert_metric_users()}</option>
							</Select>
							<span>{m.np_alert_threshold_mid()}</span>
							<Select
								value={thInterval}
								onFocus={() => setAlertFreq("threshold")}
								onChange={(e) => setThInterval(e.target.value)}
								className="w-auto"
							>
								<option value="1m">{m.np_interval_1m()}</option>
								<option value="1h">{m.np_interval_1h()}</option>
								<option value="1d">{m.np_interval_1d()}</option>
								<option value="1w">{m.np_interval_1w()}</option>
								<option value="30d">{m.np_interval_30d()}</option>
							</Select>
						</div>

						<label className="flex cursor-pointer items-center gap-2 text-sm">
							<input
								type="radio"
								name="alertfreq"
								checked={alertFreq === "later"}
								onChange={() => setAlertFreq("later")}
								className="size-4 accent-accent"
							/>
							{m.np_alert_later()}
						</label>
					</fieldset>

					<div className="border-border border-t pt-4">
						<Label>{m.np_notify_via()}</Label>
						<div className="mt-2 flex flex-wrap items-center gap-3">
							<label className="flex cursor-pointer items-center gap-2 text-sm">
								<input
									type="checkbox"
									checked={notifyEmail}
									onChange={(e) => setNotifyEmail(e.target.checked)}
									className="size-4 accent-accent"
								/>
								{m.np_notify_email()}
							</label>
							<Button variant="secondary" size="sm">
								<Slack className="size-4" />
								{m.np_connect_slack()}
							</Button>
							<Button variant="secondary" size="sm">
								<SiDiscord size={16} />
								{m.np_connect_discord()}
							</Button>
						</div>
					</div>
				</section>

				{error ? <p className="text-error text-sm">{error}</p> : null}

				<div className="flex items-center justify-end gap-3 border-border border-t pt-4">
					{!platform ? (
						<span className="text-muted text-sm">
							{m.np_select_platform_first()}
						</span>
					) : null}
					<Button type="submit" disabled={busy || !name || !platform}>
						{busy ? <Spinner className="size-4" /> : null}
						{m.np_create_button()}
					</Button>
				</div>
			</form>
		</div>
	);
}
