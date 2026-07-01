import { createFileRoute, Link } from "@tanstack/react-router";
import { Check, EyeOff, GitMerge, RotateCcw, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { AssigneePicker } from "#/components/issue/AssigneePicker";
import { IssuesToolbar } from "#/components/issue/IssuesToolbar";
import { IssueTrend } from "#/components/issue/IssueTrend";
import { PlatformBadge } from "#/components/issue/PlatformBadge";
import { PriorityControl } from "#/components/issue/PriorityControl";
import { StatusBadge } from "#/components/issue/StatusBadge";
import { PageHeader } from "#/components/PageHeader";
import { Checkbox } from "#/components/ui/checkbox";
import { Spinner } from "#/components/ui/spinner";
import {
	ApiError,
	api,
	type Bucket,
	type Issue,
	type Project,
	type SavedSearch,
	type User,
} from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatCompact } from "#/lib/format";
import { isUnread } from "#/lib/seen";
import { levelBarColor } from "#/lib/severity";
import { relativeTime, shortAge } from "#/lib/time";
import {
	DEFAULT_RANGE,
	rangeKey,
	rangeMinutes,
	type TimeRange,
	toRangeParams,
} from "#/lib/timerange";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/")({
	component: IssueListPage,
});

type Priority = "high" | "medium" | "low";

function IssueListPage() {
	const { projectId } = Route.useParams();
	const [tokens, setTokens] = useState<string[]>(["is:unresolved"]);
	const [environment, setEnvironment] = useState("");
	const [priorityFilter, setPriorityFilter] = useState("");
	const [timeRange, setTimeRange] = useState<TimeRange>(DEFAULT_RANGE);
	const [sort, setSort] = useState("last_seen");
	const [projects, setProjects] = useState<Project[]>([]);
	const [environments, setEnvironments] = useState<string[]>([]);
	const [savedSearches, setSavedSearches] = useState<SavedSearch[]>([]);
	const [issues, setIssues] = useState<Issue[] | null>(null);
	const [next, setNext] = useState<string | null>(null);
	const [error, setError] = useState("");
	const [loadingMore, setLoadingMore] = useState(false);
	const [selected, setSelected] = useState<Set<string>>(new Set());
	const [bulkBusy, setBulkBusy] = useState(false);
	const [refreshTick, setRefreshTick] = useState(0);
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const [project, setProject] = useState<Project | null>(null);
	const [users, setUsers] = useState<User[]>([]);
	const [stats, setStats] = useState<Record<string, Bucket[]>>({});
	const [trendHours, setTrendHours] = useState(24);
	// is:<status> token drives the status filter; the rest is the free-text query.
	const status = tokens.find((t) => t.startsWith("is:"))?.slice(3) ?? "";
	const query = tokens.filter((t) => !t.startsWith("is:")).join(" ");
	// Stable identity of the time filter for effect deps — a relative window must
	// not re-resolve against the clock on every render.
	const trKey = rangeKey(timeRange);
	const filterParams = () => ({
		status: status || undefined,
		query: query || undefined,
		environment: environment || undefined,
		priority: priorityFilter || undefined,
		...toRangeParams(timeRange),
		sort: sort || undefined,
	});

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
		api
			.listProjects()
			.then((ps) => active && setProjects(ps ?? []))
			.catch(() => {});
		api
			.listEnvironments(projectId)
			.then((e) => active && setEnvironments(e ?? []))
			.catch(() => {});
		api
			.listSavedSearches(projectId)
			.then((ss) => active && setSavedSearches(ss ?? []))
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
			.listIssues(projectId, filterParams())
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
	}, [
		projectId,
		status,
		query,
		environment,
		priorityFilter,
		trKey,
		sort,
		refreshTick,
	]);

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
				...filterParams(),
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

	// Merge the selected issues into the first-selected (target); the rest fold in
	// and are deleted. Destructive → confirm first.
	async function mergeSelected() {
		if (selected.size < 2 || bulkBusy) return;
		if (!window.confirm(m.issue_merge_confirm({ count: selected.size })))
			return;
		const [target, ...sources] = [...selected];
		setBulkBusy(true);
		try {
			await api.mergeIssues(target, sources);
			setSelected(new Set());
			setRefreshTick((t) => t + 1);
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBulkBusy(false);
		}
	}

	async function saveSearch(name: string) {
		try {
			const minutes = rangeMinutes(timeRange);
			await api.createSavedSearch(projectId, {
				name,
				status,
				query,
				environment,
				period_minutes: minutes,
				period_days: Math.round(minutes / 1440),
				sort,
			});
			setSavedSearches((await api.listSavedSearches(projectId)) ?? []);
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		}
	}
	function applySearch(s: SavedSearch) {
		const t: string[] = [];
		if (s.status) t.push(`is:${s.status}`);
		if (s.query) t.push(...s.query.split(" ").filter(Boolean));
		setTokens(t);
		setEnvironment(s.environment ?? "");
		setPriorityFilter("");
		const minutes = s.period_minutes ?? (s.period_days ?? 0) * 1440;
		setTimeRange({ kind: "period", minutes });
		setSort(s.sort || "last_seen");
	}
	async function deleteSearch(id: string) {
		try {
			await api.deleteSavedSearch(id);
			setSavedSearches((cur) => cur.filter((x) => x.id !== id));
		} catch {
			/* ignore */
		}
	}

	const bulkBtn =
		"inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border px-2.5 py-1 text-foreground text-xs hover:border-primary/50 disabled:opacity-50";

	// Column separator drawn in the middle of the gap-3 (−6px) via a pseudo-element,
	// so a center-aligned header label sits exactly between two separators.
	const colSep =
		"relative before:absolute before:inset-y-1 before:-left-1.5 before:w-px before:bg-border before:content-['']";

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name ?? projectId,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.issues_title() },
				]}
			/>

			<IssuesToolbar
				projectId={projectId}
				projects={projects}
				project={project}
				environments={environments}
				state={{
					tokens,
					environment,
					priority: priorityFilter,
					timeRange,
					sort,
				}}
				onChange={(next) => {
					if (next.tokens !== undefined) setTokens(next.tokens);
					if (next.environment !== undefined) setEnvironment(next.environment);
					if (next.priority !== undefined) setPriorityFilter(next.priority);
					if (next.timeRange !== undefined) setTimeRange(next.timeRange);
					if (next.sort !== undefined) setSort(next.sort);
				}}
				savedSearches={savedSearches}
				onSave={saveSearch}
				onApply={applySearch}
				onDelete={deleteSearch}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{issues === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : issues.length === 0 ? (
				<div className="grid place-items-center rounded-xl border border-border bg-card px-6 py-16 text-center shadow-sm">
					<h2 className="font-medium">{m.issues_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted-foreground text-sm">
						{m.issues_empty_desc()}
					</p>
				</div>
			) : (
				<div className="rounded-xl border border-border bg-card shadow-sm">
					{/* Header / bulk toolbar. No overflow-clip on the wrapper so the
					    priority/assignee dropdowns can escape the table bounds. */}
					<div className="relative flex h-11 items-center gap-3 rounded-t-xl border-border border-b bg-accent/40 px-3 text-[11px] text-muted-foreground">
						<div className="flex w-10 shrink-0 items-center justify-center">
							<Checkbox
								aria-label={m.issue_select_all()}
								checked={allSelected}
								onCheckedChange={toggleAll}
							/>
						</div>
						{selected.size > 0 ? (
							<div
								key="bulk"
								className="flex flex-1 animate-[fly-in_160ms_ease-out] items-center gap-2"
							>
								<span className="text-foreground text-xs">
									{m.issue_selected_count({ count: selected.size })}
								</span>
								<PriorityControl
									priority="medium"
									triggerLabel={m.issue_set_priority()}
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
								{isAdmin && selected.size >= 2 ? (
									<button
										type="button"
										className={bulkBtn}
										disabled={bulkBusy}
										onClick={mergeSelected}
									>
										<GitMerge className="size-3.5" />
										{m.issue_merge()}
									</button>
								) : null}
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
							<div
								key="cols"
								className="flex flex-1 animate-[fly-in_160ms_ease-out] items-center gap-3"
							>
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
							</div>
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
						className="cursor-pointer rounded-md border border-border px-4 py-2 text-muted-foreground text-sm hover:text-foreground disabled:opacity-50"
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
				hours === h
					? "bg-accent text-foreground"
					: "text-muted-foreground hover:text-foreground",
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
	const unread = isUnread(i.id, i.last_seen);
	const levelBar = levelBarColor(i.level);

	return (
		<li
			className={cn(
				"group relative flex items-center gap-3 border-border border-b px-3 py-2.5 last:border-b-0 hover:bg-accent/30",
				selected && "bg-primary/10/40",
			)}
		>
			{/* Row-wide click target; sits beneath interactive controls. */}
			<Link
				to="/projects/$projectId/issues/$issueId"
				params={{ projectId, issueId: i.id }}
				aria-label={i.title}
				className="absolute inset-0"
			/>

			<div className="relative z-10 flex flex-col w-10 shrink-0 items-center justify-center gap-1.5">
				<span
					role="img"
					aria-label={unread ? m.issue_unread() : undefined}
					className={cn(
						"size-2 shrink-0 rounded-full bg-primary",
						unread ? "visible" : "invisible",
					)}
				/>
				<Checkbox
					aria-label={i.title}
					checked={selected}
					onCheckedChange={onToggle}
					className={cn(
						"shrink-0",
						selected ? "visible" : "invisible group-hover:visible",
					)}
				/>
			</div>

			{/* Issue identity (pointer-events-none → the row link handles the click). */}
			<div className="pointer-events-none relative z-10 min-w-0 flex-1">
				<div className="min-w-0">
					<div className="flex items-center gap-2">
						{levelBar ? (
							<span
								role="img"
								aria-label={i.level}
								className={cn("h-3.5 w-1 shrink-0 rounded-full", levelBar)}
							/>
						) : null}
						<span className="truncate font-medium text-sm">{i.title}</span>
						{i.status !== "unresolved" ? (
							<StatusBadge status={i.status} />
						) : null}
					</div>
					{i.culprit ? (
						<div className="truncate font-mono text-[11px] text-muted-foreground">
							{i.culprit}
						</div>
					) : null}
					<div className="mt-0.5 flex items-center gap-1.5 text-[10px] text-muted-foreground">
						<PlatformBadge platform={i.platform} />
						<span className="truncate font-mono uppercase">{shortLabel}</span>
					</div>
				</div>
			</div>

			<div className="pointer-events-none relative z-10 hidden w-20 shrink-0 text-center text-muted-foreground text-xs sm:block">
				{relativeTime(i.last_seen)}
			</div>
			<div className="pointer-events-none relative z-10 hidden w-12 shrink-0 text-center text-muted-foreground text-xs md:block">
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
				<span className="tabular text-muted-foreground text-sm">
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
