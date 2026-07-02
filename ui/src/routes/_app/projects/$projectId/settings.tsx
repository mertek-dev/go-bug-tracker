import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Check, Copy, Trash2 } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { CodeBlock } from "#/components/CodeBlock";
import { PlatformSelect } from "#/components/PlatformSelect";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Checkbox } from "#/components/ui/checkbox";
import {
	Dialog,
	DialogClose,
	DialogContent,
	DialogFooter,
	DialogHeader,
	DialogTrigger,
} from "#/components/ui/dialog";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { Switch } from "#/components/ui/switch";
import { Textarea } from "#/components/ui/textarea";
import { ApiError, api, type Project, type Team } from "#/lib/api";
import { cn } from "#/lib/cn";
import { sdkSamples } from "#/lib/sdkSamples";
import { slugify, slugifyInput } from "#/lib/slug";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { invalidateProject } from "#/lib/useProject";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/settings")({
	component: ProjectSettingsPage,
});

function ProjectSettingsPage() {
	const { projectId } = Route.useParams();
	const [project, setProject] = useState<Project | null>(null);
	const [error, setError] = useState("");
	useDocumentTitle(m.issues_view_settings(), project?.name);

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

	if (error)
		return <div className="p-3 text-error text-sm sm:p-4">{error}</div>;
	if (!project) return <FullscreenSpinner />;

	const dsn = project.keys?.[0]?.dsn ?? "";
	const publicKey = project.keys?.[0]?.sentry_key ?? "";

	return (
		<div className="max-w-3xl p-3 sm:p-4">
			<Breadcrumbs
				items={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.issues_view_settings() },
				]}
			/>

			<div className="space-y-4">
				<GeneralSection project={project} onSaved={setProject} />

				<SettingsCard title={m.project_dsn_title()} desc={m.project_dsn_desc()}>
					<DsnRow value={dsn} />
					{publicKey ? (
						<div className="mt-2 flex items-center gap-2 text-xs">
							<span className="text-muted-foreground">
								{m.project_dsn_key_label()}:
							</span>
							<code className="rounded-sm border border-border bg-background px-2 py-0.5 font-mono text-code-string">
								{publicKey}
							</code>
						</div>
					) : null}
				</SettingsCard>

				<SettingsCard
					title={m.project_snippet_title()}
					desc={m.project_snippet_desc()}
				>
					<SdkSetup platform={project.platform} dsn={dsn} />
				</SettingsCard>

				<SettingsCard title={m.project_settings_title()}>
					<div className="flex items-center justify-between">
						<span className="text-muted-foreground text-sm">
							{m.project_retention_label()}
						</span>
						<span className="tabular text-sm">
							{project.retention_max_events.toLocaleString()}
						</span>
					</div>
				</SettingsCard>

				<TeamSection project={project} onMoved={setProject} />

				<DataScrubbingSection project={project} onSaved={setProject} />

				<InboundFiltersSection project={project} onSaved={setProject} />

				<GroupingSection project={project} onSaved={setProject} />

				<CodeMappingSection project={project} onSaved={setProject} />

				<HighlightsSection project={project} onSaved={setProject} />

				<DangerZoneSection project={project} />
			</div>
		</div>
	);
}

// DangerZoneSection lets an admin schedule the project for deletion (soft delete
// with a grace period), behind a confirmation dialog. Restore lives on the
// projects list — a pending project is no longer reachable here.
function DangerZoneSection({ project }: { project: Project }) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const navigate = useNavigate();
	const [open, setOpen] = useState(false);
	const [busy, setBusy] = useState(false);
	const [err, setErr] = useState("");
	if (!isAdmin) return null;

	async function del() {
		setBusy(true);
		setErr("");
		try {
			await api.deleteProject(project.id);
			invalidateProject(project.id); // so it can't be reopened from cache
			setOpen(false);
			navigate({ to: "/projects" });
		} catch (e) {
			setErr(e instanceof ApiError ? e.message : m.common_error_network());
			setBusy(false);
		}
	}

	return (
		<SettingsCard
			title={m.project_danger_zone()}
			desc={m.project_delete_desc()}
			className="border-destructive/40"
		>
			<Dialog open={open} onOpenChange={setOpen}>
				<DialogTrigger asChild>
					<Button variant="destructive" size="sm">
						<Trash2 className="size-4" />
						{m.project_delete_button()}
					</Button>
				</DialogTrigger>
				<DialogContent className="max-w-md">
					<DialogHeader
						title={m.project_delete_confirm_title({ name: project.name })}
						description={m.project_delete_confirm_desc()}
					/>
					{err ? <p className="text-error text-sm">{err}</p> : null}
					<DialogFooter>
						<DialogClose asChild>
							<Button type="button" variant="ghost" size="sm">
								{m.common_cancel()}
							</Button>
						</DialogClose>
						<Button
							variant="destructive"
							size="sm"
							disabled={busy}
							onClick={del}
						>
							{m.project_delete_button()}
						</Button>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</SettingsCard>
	);
}

// SettingsCard is the shared shell for every project-settings section: a Card
// with a title + optional description header, then the section's content.
function SettingsCard({
	title,
	desc,
	children,
	className,
}: {
	title: string;
	desc?: string;
	children: ReactNode;
	className?: string;
}) {
	return (
		<Card className={cn("p-4 sm:p-5", className)}>
			<div className="mb-4">
				<h2 className="font-medium text-sm">{title}</h2>
				{desc ? (
					<p className="mt-1 text-muted-foreground text-sm">{desc}</p>
				) : null}
			</div>
			{children}
		</Card>
	);
}

function HighlightsSection({
	project,
	onSaved,
}: {
	project: Project;
	onSaved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const [text, setText] = useState(
		(project.highlights?.paths ?? []).join("\n"),
	);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");

	async function save() {
		setBusy(true);
		setMsg("");
		try {
			const paths = text
				.split("\n")
				.map((l) => l.trim())
				.filter(Boolean);
			const updated = await api.updateProject(project.id, {
				highlights: { paths },
			});
			onSaved(updated);
			setText((updated.highlights?.paths ?? []).join("\n"));
			setMsg(m.project_saved());
		} catch {
			setMsg(m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	return (
		<SettingsCard title={m.highlights_title()} desc={m.highlights_desc()}>
			{isAdmin ? (
				<div className="max-w-md space-y-3">
					<Field id="hl-paths" label={m.highlights_paths_label()}>
						<Textarea
							id="hl-paths"
							value={text}
							onChange={(e) => setText(e.target.value)}
							rows={6}
							className="font-mono text-xs"
							placeholder={"release\ncontexts.browser.name\nuser.email"}
						/>
					</Field>
					<p className="text-muted-foreground text-xs">{m.highlights_hint()}</p>
					<div className="flex items-center gap-3">
						<Button onClick={save} disabled={busy}>
							{m.common_save()}
						</Button>
						{msg ? (
							<span className="text-muted-foreground text-sm">{msg}</span>
						) : null}
					</div>
				</div>
			) : (
				<p className="text-muted-foreground text-sm">
					{(project.highlights?.paths?.length ?? 0) > 0
						? m.highlights_custom()
						: m.highlights_default()}
				</p>
			)}
		</SettingsCard>
	);
}

function CodeMappingSection({
	project,
	onSaved,
}: {
	project: Project;
	onSaved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const c = project.code_mapping ?? {};
	const [provider, setProvider] = useState<string>(c.provider || "github");
	const [repoUrl, setRepoUrl] = useState(c.repo_url ?? "");
	const [branch, setBranch] = useState(c.branch ?? "");
	const [pathPrefix, setPathPrefix] = useState(c.path_prefix ?? "");
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");

	async function save() {
		setBusy(true);
		setMsg("");
		try {
			const updated = await api.updateProject(project.id, {
				code_mapping: {
					provider: provider as "github" | "gitlab",
					repo_url: repoUrl.trim(),
					branch: branch.trim(),
					path_prefix: pathPrefix.trim(),
				},
			});
			onSaved(updated);
			setMsg(m.project_saved());
		} catch {
			setMsg(m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	return (
		<SettingsCard title={m.codemap_title()} desc={m.codemap_desc()}>
			{isAdmin ? (
				<div className="max-w-md space-y-4">
					<Field id="cm-provider" label={m.codemap_provider()}>
						<Select
							id="cm-provider"
							value={provider}
							onChange={(e) => setProvider(e.target.value)}
						>
							<option value="github">GitHub</option>
							<option value="gitlab">GitLab</option>
						</Select>
					</Field>
					<Field id="cm-repo" label={m.codemap_repo_url()}>
						<Input
							id="cm-repo"
							value={repoUrl}
							onChange={(e) => setRepoUrl(e.target.value)}
							placeholder="https://github.com/org/repo"
						/>
					</Field>
					<Field id="cm-branch" label={m.codemap_branch()}>
						<Input
							id="cm-branch"
							value={branch}
							onChange={(e) => setBranch(e.target.value)}
							placeholder="main"
						/>
					</Field>
					<Field id="cm-prefix" label={m.codemap_path_prefix()}>
						<Input
							id="cm-prefix"
							value={pathPrefix}
							onChange={(e) => setPathPrefix(e.target.value)}
							className="font-mono"
							placeholder="/app/"
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button onClick={save} disabled={busy}>
							{m.common_save()}
						</Button>
						{msg ? (
							<span className="text-muted-foreground text-sm">{msg}</span>
						) : null}
					</div>
				</div>
			) : (
				<p className="text-muted-foreground text-sm">
					{project.code_mapping?.repo_url ? m.codemap_on() : m.codemap_off()}
				</p>
			)}
		</SettingsCard>
	);
}

type RuleRow = {
	type: string;
	value: string;
	transaction: string;
	fingerprint: string;
};

function GroupingSection({
	project,
	onSaved,
}: {
	project: Project;
	onSaved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const g = project.grouping_config ?? {};
	const [parameterize, setParameterize] = useState(
		g.parameterize_message ?? false,
	);
	const [rules, setRules] = useState<RuleRow[]>(
		(g.rules ?? []).map((r) => ({
			type: r.type ?? "",
			value: r.value ?? "",
			transaction: r.transaction ?? "",
			fingerprint: (r.fingerprint ?? []).join(", "),
		})),
	);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");

	const setRule = (i: number, patch: Partial<RuleRow>) =>
		setRules((rs) => rs.map((r, j) => (j === i ? { ...r, ...patch } : r)));
	const addRule = () =>
		setRules((rs) => [
			...rs,
			{ type: "", value: "", transaction: "", fingerprint: "" },
		]);
	const removeRule = (i: number) =>
		setRules((rs) => rs.filter((_, j) => j !== i));

	async function save() {
		setBusy(true);
		setMsg("");
		try {
			const updated = await api.updateProject(project.id, {
				grouping_config: {
					parameterize_message: parameterize,
					rules: rules
						.map((r) => ({
							type: r.type.trim(),
							value: r.value.trim(),
							transaction: r.transaction.trim(),
							fingerprint: r.fingerprint
								.split(",")
								.map((x) => x.trim())
								.filter(Boolean),
						}))
						.filter((r) => r.fingerprint.length > 0),
				},
			});
			onSaved(updated);
			setMsg(m.project_saved());
		} catch {
			setMsg(m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	return (
		<SettingsCard
			title={m.grouping_settings_title()}
			desc={m.grouping_settings_desc()}
		>
			{isAdmin ? (
				<div className="max-w-xl space-y-3">
					<ToggleRow
						label={m.grouping_parameterize()}
						checked={parameterize}
						onChange={setParameterize}
					/>
					<div>
						<div className="mb-1.5 font-medium text-sm">
							{m.grouping_rules_label()}
						</div>
						<p className="mb-2 text-muted-foreground text-xs">
							{m.grouping_rules_hint()}
						</p>
						<div className="space-y-2">
							{rules.map((r, i) => (
								// biome-ignore lint/suspicious/noArrayIndexKey: rows are positional
								<div key={i} className="rounded-md border border-border p-2">
									<div className="grid grid-cols-3 gap-2">
										<Input
											value={r.type}
											onChange={(e) => setRule(i, { type: e.target.value })}
											placeholder={m.grouping_match_type()}
											className="h-8"
										/>
										<Input
											value={r.value}
											onChange={(e) => setRule(i, { value: e.target.value })}
											placeholder={m.grouping_match_value()}
											className="h-8"
										/>
										<Input
											value={r.transaction}
											onChange={(e) =>
												setRule(i, { transaction: e.target.value })
											}
											placeholder={m.grouping_match_transaction()}
											className="h-8"
										/>
									</div>
									<div className="mt-2 flex items-center gap-2">
										<Input
											value={r.fingerprint}
											onChange={(e) =>
												setRule(i, { fingerprint: e.target.value })
											}
											placeholder={m.grouping_fingerprint_placeholder()}
											className="h-8 flex-1 font-mono"
										/>
										<Button
											variant="ghost"
											size="sm"
											onClick={() => removeRule(i)}
										>
											{m.grouping_rule_remove()}
										</Button>
									</div>
								</div>
							))}
						</div>
						<Button
							variant="secondary"
							size="sm"
							className="mt-2"
							onClick={addRule}
						>
							{m.grouping_rule_add()}
						</Button>
					</div>
					<div className="flex items-center gap-3">
						<Button onClick={save} disabled={busy}>
							{m.common_save()}
						</Button>
						{msg ? (
							<span className="text-muted-foreground text-sm">{msg}</span>
						) : null}
					</div>
				</div>
			) : (
				<p className="text-muted-foreground text-sm">
					{parameterize || rules.length > 0
						? m.grouping_settings_on()
						: m.grouping_settings_off()}
				</p>
			)}
		</SettingsCard>
	);
}

function InboundFiltersSection({
	project,
	onSaved,
}: {
	project: Project;
	onSaved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const f = project.inbound_filters ?? {};
	const [crawlers, setCrawlers] = useState(f.crawlers ?? false);
	const [legacy, setLegacy] = useState(f.legacy_browsers ?? false);
	const [localhost, setLocalhost] = useState(f.localhost ?? false);
	const [releases, setReleases] = useState((f.releases ?? []).join("\n"));
	const [messages, setMessages] = useState((f.messages ?? []).join("\n"));
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");

	const lines = (s: string) =>
		s
			.split("\n")
			.map((x) => x.trim())
			.filter(Boolean);

	async function save() {
		setBusy(true);
		setMsg("");
		try {
			const updated = await api.updateProject(project.id, {
				inbound_filters: {
					crawlers,
					legacy_browsers: legacy,
					localhost,
					releases: lines(releases),
					messages: lines(messages),
				},
			});
			onSaved(updated);
			setMsg(m.project_saved());
		} catch {
			setMsg(m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	const on = crawlers || legacy || localhost;

	return (
		<SettingsCard title={m.filters_title()} desc={m.filters_desc()}>
			{isAdmin ? (
				<div className="max-w-md space-y-3">
					<ToggleRow
						label={m.filters_crawlers()}
						checked={crawlers}
						onChange={setCrawlers}
					/>
					<ToggleRow
						label={m.filters_legacy()}
						checked={legacy}
						onChange={setLegacy}
					/>
					<ToggleRow
						label={m.filters_localhost()}
						checked={localhost}
						onChange={setLocalhost}
					/>
					<Field id="filter-releases" label={m.filters_releases_label()}>
						<Textarea
							id="filter-releases"
							value={releases}
							onChange={(e) => setReleases(e.target.value)}
							rows={2}
							className="font-mono"
							placeholder={"v1.2.3"}
						/>
					</Field>
					<Field id="filter-messages" label={m.filters_messages_label()}>
						<Textarea
							id="filter-messages"
							value={messages}
							onChange={(e) => setMessages(e.target.value)}
							rows={2}
							className="font-mono"
							placeholder={"chunk \\d+ failed"}
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button onClick={save} disabled={busy}>
							{m.common_save()}
						</Button>
						{msg ? (
							<span className="text-muted-foreground text-sm">{msg}</span>
						) : null}
					</div>
				</div>
			) : (
				<p className="text-muted-foreground text-sm">
					{on ? m.filters_on() : m.filters_off()}
				</p>
			)}
		</SettingsCard>
	);
}

function ToggleRow({
	label,
	checked,
	onChange,
}: {
	label: string;
	checked: boolean;
	onChange: (v: boolean) => void;
}) {
	return (
		<label className="flex cursor-pointer items-center justify-between gap-3 rounded-md border border-border px-3 py-2 text-sm">
			<span>{label}</span>
			<Switch checked={checked} onCheckedChange={onChange} />
		</label>
	);
}

function DataScrubbingSection({
	project,
	onSaved,
}: {
	project: Project;
	onSaved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const [defaults, setDefaults] = useState(project.scrub_defaults);
	const [fields, setFields] = useState((project.scrub_fields ?? []).join("\n"));
	const [regexes, setRegexes] = useState(
		(project.scrub_regexes ?? []).join("\n"),
	);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");

	const lines = (s: string) =>
		s
			.split("\n")
			.map((x) => x.trim())
			.filter(Boolean);

	async function save() {
		setBusy(true);
		setMsg("");
		try {
			const updated = await api.updateProject(project.id, {
				scrub: {
					defaults,
					fields: lines(fields),
					regexes: lines(regexes),
				},
			});
			onSaved(updated);
			setMsg(m.project_saved());
		} catch {
			setMsg(m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	return (
		<SettingsCard title={m.scrub_title()} desc={m.scrub_desc()}>
			{isAdmin ? (
				<div className="max-w-md space-y-4">
					<label className="flex cursor-pointer items-start gap-2 text-sm">
						<Checkbox
							checked={defaults}
							onCheckedChange={(v) => setDefaults(v === true)}
							className="mt-0.5"
						/>
						<span>{m.scrub_defaults_label()}</span>
					</label>
					<Field id="scrub-fields" label={m.scrub_fields_label()}>
						<Textarea
							id="scrub-fields"
							value={fields}
							onChange={(e) => setFields(e.target.value)}
							rows={3}
							className="font-mono"
							placeholder={"x_session\ninternal_token"}
						/>
					</Field>
					<Field id="scrub-regexes" label={m.scrub_regexes_label()}>
						<Textarea
							id="scrub-regexes"
							value={regexes}
							onChange={(e) => setRegexes(e.target.value)}
							rows={3}
							className="font-mono"
							placeholder={"ORD-\\d+"}
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button onClick={save} disabled={busy}>
							{m.common_save()}
						</Button>
						{msg ? (
							<span className="text-muted-foreground text-sm">{msg}</span>
						) : null}
					</div>
				</div>
			) : (
				<p className="text-muted-foreground text-sm">
					{project.scrub_defaults ? m.scrub_on() : m.scrub_off()}
				</p>
			)}
		</SettingsCard>
	);
}

function GeneralSection({
	project,
	onSaved,
}: {
	project: Project;
	onSaved: (p: Project) => void;
}) {
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const [name, setName] = useState(project.name);
	const [slug, setSlug] = useState(project.slug);
	const [platform, setPlatform] = useState(project.platform);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");
	const [err, setErr] = useState("");

	const dirty =
		name.trim() !== project.name ||
		slugify(slug) !== project.slug ||
		platform !== project.platform;

	async function save() {
		setBusy(true);
		setMsg("");
		setErr("");
		try {
			const updated = await api.updateProject(project.id, {
				name: name.trim(),
				slug: slugify(slug),
				platform,
			});
			onSaved(updated);
			setName(updated.name);
			setSlug(updated.slug);
			setPlatform(updated.platform);
			setMsg(m.project_saved());
		} catch (e) {
			setErr(e instanceof ApiError ? e.message : m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	return (
		<SettingsCard title={m.project_general_title()}>
			{isAdmin ? (
				<div className="max-w-md space-y-4">
					<Field id="project-name" label={m.project_name_label()} required>
						<Input
							id="project-name"
							className="w-full"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</Field>
					<Field
						id="project-slug"
						label={m.project_slug_label()}
						hint={m.project_slug_hint()}
						required
					>
						<Input
							id="project-slug"
							className="w-full font-mono"
							value={slug}
							onChange={(e) => setSlug(slugifyInput(e.target.value))}
							onBlur={() => setSlug(slugify(slug))}
						/>
					</Field>
					<Field
						id="project-platform"
						label={m.project_platform_label()}
						hint={m.project_platform_hint()}
					>
						<PlatformSelect
							className="w-full"
							value={platform}
							onChange={setPlatform}
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button size="sm" disabled={busy || !dirty} onClick={save}>
							{m.common_save()}
						</Button>
						{msg ? <span className="text-success text-sm">{msg}</span> : null}
						{err ? <span className="text-error text-sm">{err}</span> : null}
					</div>
				</div>
			) : (
				<div className="text-sm">
					<div className="font-medium">{project.name}</div>
					<div className="mt-0.5 font-mono text-muted-foreground text-xs">
						{project.slug}
					</div>
					<p className="mt-2 text-muted-foreground text-xs">
						{m.project_admin_only()}
					</p>
				</div>
			)}
		</SettingsCard>
	);
}

function SdkSetup({ platform, dsn }: { platform: string; dsn: string }) {
	const samples = sdkSamples(platform, dsn);
	const [active, setActive] = useState(samples[0]?.key ?? "");
	const current = samples.find((s) => s.key === active) ?? samples[0];

	return (
		<div>
			<div className="flex flex-wrap gap-1 border-border border-b">
				{samples.map((s) => (
					<button
						key={s.key}
						type="button"
						onClick={() => setActive(s.key)}
						className={`-mb-px cursor-pointer border-b-2 px-3 py-1.5 text-sm transition-colors ${
							s.key === current?.key
								? "border-primary text-foreground"
								: "border-transparent text-muted-foreground hover:text-foreground"
						}`}
					>
						{s.label}
					</button>
				))}
			</div>
			{current ? (
				<CodeBlock className="mt-3 bg-background" code={current.code} />
			) : null}
		</div>
	);
}

// DsnRow shows the DSN with each part colorized (scheme · key · host · project)
// plus a copy button.
function DsnRow({ value }: { value: string }) {
	const [copied, setCopied] = useState(false);
	async function copy() {
		await navigator.clipboard.writeText(value);
		setCopied(true);
		setTimeout(() => setCopied(false), 1500);
	}
	return (
		<div className="flex items-center gap-2">
			<code className="min-w-0 max-w-md flex-1 overflow-x-auto whitespace-nowrap rounded-md border border-border bg-background px-3 py-2 font-mono text-xs">
				<DsnParts value={value} />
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

function DsnParts({ value }: { value: string }) {
	// scheme://key@host/project_number
	const match = value.match(/^(\w+:\/\/)([^@]+)(@)([^/]+)(\/)(.+)$/);
	if (!match) return <span className="text-foreground">{value || "—"}</span>;
	const [, scheme, key, at, host, slash, project] = match;
	return (
		<>
			<span className="text-code-punct">{scheme}</span>
			<span className="text-code-string">{key}</span>
			<span className="text-muted-foreground">{at}</span>
			<span className="text-foreground">{host}</span>
			<span className="text-muted-foreground">{slash}</span>
			<span className="text-code-number">{project}</span>
		</>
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
		<SettingsCard title={m.project_team()} desc={m.project_team_desc()}>
			{isAdmin ? (
				<div className="flex items-center gap-2">
					<Select
						aria-label={m.project_team()}
						className="max-w-md flex-1"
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
				<p className="text-sm">{currentName}</p>
			)}
		</SettingsCard>
	);
}
