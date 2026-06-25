import { createFileRoute, Link } from "@tanstack/react-router";
import { Check, EyeOff, Rocket, RotateCcw, Settings, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { AssigneePicker } from "#/components/issue/AssigneePicker";
import { IssueTrend } from "#/components/issue/IssueTrend";
import { PlatformBadge } from "#/components/issue/PlatformBadge";
import { PriorityControl } from "#/components/issue/PriorityControl";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { StatusBadge } from "#/components/issue/StatusBadge";
import { Input } from "#/components/ui/input";
import { Spinner } from "#/components/ui/spinner";
import {
	ApiError,
	api,
	type Bucket,
	type Issue,
	type Project,
	type User,
} from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatCompact } from "#/lib/format";
import { relativeTime, shortAge } from "#/lib/time";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/")({
	component: IssueListPage,
});

type Priority = "high" | "medium" | "low";

function IssueListPage() {
	const { projectId } = Route.useParams();
	const [status, setStatus] = useState("unresolved");
	const [queryInput, setQueryInput] = useState("");
	const [query, setQuery] = useState("");
	const [issues, setIssues] = useState<Issue[] | null>(null);
	const [next, setNext] = useState<string | null>(null);
	const [error, setError] = useState("");
	const [loadingMore, setLoadingMore] = useState(false);
	const [selected, setSelected] = useState<Set<string>>(new Set());
	const [bulkBusy, setBulkBusy] = useState(false);
	const [refreshTick, setRefreshTick] = useState(0);
	const [project, setProject] = useState<Project | null>(null);
	const [users, setUsers] = useState<User[]>([]);
	const [stats, setStats] = useState<Record<string, Bucket[]>>({});
	const [trendHours, setTrendHours] = useState(24);

	// Debounce the search box.
	useEffect(() => {
		const t = setTimeout(() => setQuery(queryInput), 300);
		return () => clearTimeout(t);
	}, [queryInput]);

	// Project (for the short-id label) + assignable users, once per project.
	useEffect(() => {
		let active = true;
		api
			.getProject(projectId)
			.then((p) => active && setProject(p))
			.catch(() => {});
		api
			.listUsers()
			.then((u) => active && setUsers(u ?? []))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [projectId]);

	// biome-ignore lint/correctness/useExhaustiveDependencies: refreshTick is a manual re-fetch trigger after bulk actions
	useEffect(() => {
		let active = true;
		setIssues(null);
		setError("");
		setSelected(new Set());
		api
			.listIssues(projectId, {
				status: status || undefined,
				query: query || undefined,
			})
			.then((p) => {
				if (!active) return;
				setIssues(p.data);
				setNext(p.next);
			})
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
	}, [projectId, status, query, refreshTick]);

	// Batch-fetch sparkline buckets for the visible issues. Keyed by the id set
	// (not the array identity) so optimistic priority/assignee edits don't refetch.
	const idsKey = (issues ?? []).map((i) => i.id).join(",");
	useEffect(() => {
		if (!idsKey) {
			setStats({});
			return;
		}
		let active = true;
		api
			.batchIssueStats(projectId, idsKey.split(","), trendHours)
			.then((s) => active && setStats(s ?? {}))
			.catch(() => active && setStats({}));
		return () => {
			active = false;
		};
	}, [idsKey, trendHours, projectId]);

	async function loadMore() {
		if (!next) return;
		setLoadingMore(true);
		try {
			const p = await api.listIssues(projectId, {
				status: status || undefined,
				query: query || undefined,
				cursor: next,
			});
			setIssues((cur) => [...(cur ?? []), ...p.data]);
			setNext(p.next);
		} catch {
			/* ignore */
		} finally {
			setLoadingMore(false);
		}
	}

	const ids = issues?.map((i) => i.id) ?? [];
	const allSelected = ids.length > 0 && ids.every((id) => selected.has(id));

	function toggle(id: string) {
		setSelected((prev) => {
			const n = new Set(prev);
			if (n.has(id)) n.delete(id);
			else n.add(id);
			return n;
		});
	}

	function toggleAll() {
		setSelected(allSelected ? new Set() : new Set(ids));
	}

	function patchIssue(id: string, patch: Partial<Issue>) {
		setIssues(
			(cur) => cur?.map((i) => (i.id === id ? { ...i, ...patch } : i)) ?? cur,
		);
	}

	async function changePriority(id: string, p: Priority) {
		patchIssue(id, { priority: p }); // optimistic
		try {
			await api.setPriority(id, p);
		} catch {
			setRefreshTick((t) => t + 1);
		}
	}

	async function changeAssignee(id: string, userId: string | null) {
		patchIssue(id, { assignee_id: userId ?? undefined });
		try {
			await api.assignIssue(id, userId);
		} catch {
			setRefreshTick((t) => t + 1);
		}
	}

	async function bulk(fn: (id: string) => Promise<unknown>) {
		if (selected.size === 0 || bulkBusy) return;
		setBulkBusy(true);
		try {
			await Promise.all([...selected].map((id) => fn(id)));
			setSelected(new Set());
			setRefreshTick((t) => t + 1);
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBulkBusy(false);
		}
	}

	const tab = (key: string, label: string) => (
		<button
			key={key || "all"}
			type="button"
			onClick={() => setStatus(key)}
			className={cn(
				"cursor-pointer rounded-md px-3 py-1.5 font-medium text-sm transition-colors",
				status === key
					? "bg-elevated text-fg"
					: "text-muted hover:bg-elevated/60 hover:text-fg",
			)}
		>
			{label}
		</button>
	);

	const bulkBtn =
		"inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border px-2.5 py-1 text-fg text-xs hover:border-accent/50 disabled:opacity-50";

	// Column separator drawn in the middle of the gap-3 (−6px) via a pseudo-element,
	// so a center-aligned header label sits exactly between two separators.
	const colSep =
		"relative before:absolute before:inset-y-1 before:-left-1.5 before:w-px before:bg-border before:content-['']";

	return (
		<div className="px-6 py-8">
			<header className="mb-5 flex items-center justify-between">
				<h1 className="font-semibold text-lg">{m.issues_title()}</h1>
				<div className="flex items-center gap-2">
					<Link
						to="/projects/$projectId/releases"
						params={{ projectId }}
						className="inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border px-3 py-1.5 text-muted text-sm hover:text-fg"
					>
						<Rocket className="size-4" />
						{m.issues_view_releases()}
					</Link>
					<Link
						to="/projects/$projectId/settings"
						params={{ projectId }}
						className="inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border px-3 py-1.5 text-muted text-sm hover:text-fg"
					>
						<Settings className="size-4" />
						{m.issues_view_settings()}
					</Link>
				</div>
			</header>

			<div className="mb-4 flex flex-wrap items-center gap-2">
				<div className="flex gap-1">
					{tab("unresolved", m.issue_status_unresolved())}
					{tab("resolved", m.issue_status_resolved())}
					{tab("ignored", m.issue_status_ignored())}
					{tab("", m.issue_status_all())}
				</div>
				<Input
					value={queryInput}
					onChange={(e) => setQueryInput(e.target.value)}
					placeholder={m.issues_search_placeholder()}
					className="ml-auto max-w-xs"
				/>
			</div>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{issues === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : issues.length === 0 ? (
				<div className="grid place-items-center rounded-lg border border-border px-6 py-16 text-center">
					<h2 className="font-medium">{m.issues_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted text-sm">
						{m.issues_empty_desc()}
					</p>
				</div>
			) : (
				<div className="rounded-lg border border-border">
					{/* Header / bulk toolbar. No overflow-clip on the wrapper so the
					    priority/assignee dropdowns can escape the table bounds. */}
					<div className="flex items-center gap-3 rounded-t-lg border-border border-b bg-elevated/40 px-3 py-2 text-[11px] text-muted">
						<div className="flex w-7 shrink-0 items-center">
							<input
								type="checkbox"
								aria-label={m.issue_select_all()}
								checked={allSelected}
								onChange={toggleAll}
								className="size-4 shrink-0 cursor-pointer accent-accent"
							/>
						</div>
						{selected.size > 0 ? (
							<div className="flex flex-1 items-center gap-2">
								<span className="text-fg text-xs">
									{m.issue_selected_count({ count: selected.size })}
								</span>
								<PriorityControl
									priority="medium"
									disabled={bulkBusy}
									onChange={(p) => bulk((id) => api.setPriority(id, p))}
								/>
								<button
									type="button"
									className={bulkBtn}
									disabled={bulkBusy}
									onClick={() => bulk((id) => api.resolveIssue(id))}
								>
									<Check className="size-3.5" />
									{m.issue_resolve()}
								</button>
								<button
									type="button"
									className={bulkBtn}
									disabled={bulkBusy}
									onClick={() => bulk((id) => api.muteIssue(id))}
								>
									<EyeOff className="size-3.5" />
									{m.issue_mute()}
								</button>
								<button
									type="button"
									className={bulkBtn}
									disabled={bulkBusy}
									onClick={() => bulk((id) => api.unmuteIssue(id))}
								>
									<RotateCcw className="size-3.5" />
									{m.issue_unresolve()}
								</button>
								<button
									type="button"
									className={bulkBtn}
									disabled={bulkBusy}
									onClick={() => setSelected(new Set())}
								>
									<X className="size-3.5" />
									{m.issue_bulk_clear()}
								</button>
							</div>
						) : (
							<>
								<div className="min-w-0 flex-1 font-medium uppercase tracking-wide">
									{m.issue_col_issue()}
								</div>
								<div
									className={`hidden w-20 shrink-0 text-center font-medium uppercase tracking-wide sm:block ${colSep}`}
								>
									{m.issue_col_last_seen()}
								</div>
								<div
									className={`hidden w-12 shrink-0 text-center font-medium uppercase tracking-wide md:block ${colSep}`}
								>
									{m.issue_col_age()}
								</div>
								<div
									className={`hidden w-28 shrink-0 items-center justify-center gap-2 lg:flex ${colSep}`}
								>
									<span className="font-medium uppercase tracking-wide">
										{m.issue_col_trend()}
									</span>
									<TrendToggle hours={trendHours} onChange={setTrendHours} />
								</div>
								<div
									className={`w-14 shrink-0 text-center font-medium uppercase tracking-wide ${colSep}`}
								>
									{m.issue_col_events()}
								</div>
								<div
									className={`hidden w-14 shrink-0 text-center font-medium uppercase tracking-wide sm:block ${colSep}`}
								>
									{m.issue_col_users()}
								</div>
								<div
									className={`w-16 shrink-0 text-center font-medium uppercase tracking-wide ${colSep}`}
								>
									{m.issue_col_priority()}
								</div>
								<div
									className={`w-16 shrink-0 text-center font-medium uppercase tracking-wide ${colSep}`}
								>
									{m.issue_col_assignee()}
								</div>
							</>
						)}
					</div>

					<ul>
						{issues.map((i) => (
							<IssueRow
								key={i.id}
								issue={i}
								projectId={projectId}
								projectSlug={project?.slug}
								selected={selected.has(i.id)}
								buckets={stats[i.id] ?? []}
								trendHours={trendHours}
								users={users}
								onToggle={() => toggle(i.id)}
								onPriority={(p) => changePriority(i.id, p)}
								onAssignee={(u) => changeAssignee(i.id, u)}
							/>
						))}
					</ul>
				</div>
			)}
			{next ? (
				<div className="mt-4 grid place-items-center">
					<button
						type="button"
						onClick={loadMore}
						disabled={loadingMore}
						className="cursor-pointer rounded-md border border-border px-4 py-2 text-muted text-sm hover:text-fg disabled:opacity-50"
					>
						{loadingMore ? (
							<Spinner className="size-4" />
						) : (
							m.issues_load_more()
						)}
					</button>
				</div>
			) : null}
		</div>
	);
}

function TrendToggle({
	hours,
	onChange,
}: {
	hours: number;
	onChange: (h: number) => void;
}) {
	const opt = (h: number, label: string) => (
		<button
			type="button"
			onClick={() => onChange(h)}
			className={cn(
				"cursor-pointer rounded px-1 py-0.5 text-[10px]",
				hours === h ? "bg-elevated text-fg" : "text-muted hover:text-fg",
			)}
		>
			{label}
		</button>
	);
	return (
		<span className="flex items-center gap-0.5 normal-case">
			{opt(24, m.trend_window_24h())}
			{opt(24 * 14, m.trend_window_14d())}
		</span>
	);
}

function IssueRow({
	issue: i,
	projectId,
	projectSlug,
	selected,
	buckets,
	trendHours,
	users,
	onToggle,
	onPriority,
	onAssignee,
}: {
	issue: Issue;
	projectId: string;
	projectSlug?: string;
	selected: boolean;
	buckets: Bucket[];
	trendHours: number;
	users: User[];
	onToggle: () => void;
	onPriority: (p: Priority) => void;
	onAssignee: (userId: string | null) => void;
}) {
	const shortLabel = useMemo(
		() =>
			projectSlug
				? `${projectSlug.toUpperCase()}-${i.short_id}`
				: `#${i.short_id}`,
		[projectSlug, i.short_id],
	);

	return (
		<li
			className={cn(
				"group relative flex items-center gap-3 border-border border-b px-3 py-2.5 last:border-b-0 hover:bg-elevated/30",
				selected && "bg-accent-soft/40",
			)}
		>
			{/* Row-wide click target; sits beneath interactive controls. */}
			<Link
				to="/projects/$projectId/issues/$issueId"
				params={{ projectId, issueId: i.id }}
				aria-label={i.title}
				className="absolute inset-0"
			/>

			<div className="relative z-10 flex w-7 shrink-0 items-center">
				<input
					type="checkbox"
					aria-label={i.title}
					checked={selected}
					onChange={onToggle}
					className="size-4 shrink-0 cursor-pointer accent-accent"
				/>
			</div>

			{/* Issue identity (pointer-events-none → the row link handles the click). */}
			<div className="pointer-events-none relative z-10 flex min-w-0 flex-1 items-start gap-2">
				<SeverityDot level={i.level} className="mt-1" />
				<div className="min-w-0">
					<div className="flex items-center gap-2">
						<span className="truncate font-medium text-sm">{i.title}</span>
						{i.status !== "unresolved" ? (
							<StatusBadge status={i.status} />
						) : null}
					</div>
					{i.culprit ? (
						<div className="truncate font-mono text-[11px] text-muted">
							{i.culprit}
						</div>
					) : null}
					<div className="mt-0.5 flex items-center gap-1.5 text-[10px] text-muted">
						<PlatformBadge platform={i.platform} />
						<span className="truncate font-mono uppercase">{shortLabel}</span>
					</div>
				</div>
			</div>

			<div className="pointer-events-none relative z-10 hidden w-20 shrink-0 text-center text-muted text-xs sm:block">
				{relativeTime(i.last_seen)}
			</div>
			<div className="pointer-events-none relative z-10 hidden w-12 shrink-0 text-center text-muted text-xs md:block">
				{shortAge(i.first_seen)}
			</div>
			{/* Not pointer-events-none: the bars need hover for their tooltip. */}
			<div className="relative z-10 hidden w-28 shrink-0 lg:block">
				<IssueTrend
					buckets={buckets}
					windowHours={trendHours}
					firstSeen={i.first_seen}
				/>
			</div>
			<div className="pointer-events-none relative z-10 w-14 shrink-0 text-center">
				<span className="tabular font-medium text-sm">
					{formatCompact(i.times_seen)}
				</span>
			</div>
			<div className="pointer-events-none relative z-10 hidden w-14 shrink-0 text-center sm:block">
				<span className="tabular text-muted text-sm">
					{formatCompact(i.users_seen)}
				</span>
			</div>
			<div className="relative z-10 flex w-16 shrink-0 justify-center">
				<PriorityControl priority={i.priority} onChange={onPriority} />
			</div>
			<div className="relative z-10 flex w-16 shrink-0 justify-center">
				<AssigneePicker
					assigneeId={i.assignee_id}
					users={users}
					onChange={onAssignee}
				/>
			</div>
		</li>
	);
}
