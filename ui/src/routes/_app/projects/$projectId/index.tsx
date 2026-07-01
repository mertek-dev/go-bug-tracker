import { createFileRoute } from "@tanstack/react-router";
import type { RowSelectionState } from "@tanstack/react-table";
import { Bug, Check, EyeOff, GitMerge, RotateCcw, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { EmptyState } from "#/components/EmptyState";
import { IssuesDataTable } from "#/components/issue/IssuesDataTable";
import { IssuesToolbar } from "#/components/issue/IssuesToolbar";
import { PriorityControl } from "#/components/issue/PriorityControl";
import { PageHeader } from "#/components/PageHeader";
import { Button } from "#/components/ui/button";
import { Skeleton } from "#/components/ui/skeleton";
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
	const [environments, setEnvironments] = useState<string[]>([]);
	const [savedSearches, setSavedSearches] = useState<SavedSearch[]>([]);
	const [issues, setIssues] = useState<Issue[] | null>(null);
	const [next, setNext] = useState<string | null>(null);
	const [error, setError] = useState("");
	const [loadingMore, setLoadingMore] = useState(false);
	const [rowSelection, setRowSelection] = useState<RowSelectionState>({});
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
	const selectedIds = useMemo(
		() => Object.keys(rowSelection).filter((id) => rowSelection[id]),
		[rowSelection],
	);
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
		setRowSelection({});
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
		if (selectedIds.length === 0 || bulkBusy) return;
		setBulkBusy(true);
		try {
			await Promise.all(selectedIds.map((id) => fn(id)));
			setRowSelection({});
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
		if (selectedIds.length < 2 || bulkBusy) return;
		if (!window.confirm(m.issue_merge_confirm({ count: selectedIds.length })))
			return;
		const [target, ...sources] = selectedIds;
		setBulkBusy(true);
		try {
			await api.mergeIssues(target, sources);
			setRowSelection({});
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

	// The bulk-action bar shown in the table header while rows are selected.
	const bulkBar = (
		<div className="flex flex-wrap items-center gap-2">
			<span className="mr-1 font-medium text-foreground text-xs">
				{m.issue_selected_count({ count: selectedIds.length })}
			</span>
			<PriorityControl
				priority="medium"
				triggerLabel={m.issue_set_priority()}
				disabled={bulkBusy}
				onChange={(p) => bulk((id) => api.setPriority(id, p))}
			/>
			<Button
				variant="outline"
				size="sm"
				disabled={bulkBusy}
				onClick={() => bulk((id) => api.resolveIssue(id))}
			>
				<Check className="size-3.5" />
				{m.issue_resolve()}
			</Button>
			<Button
				variant="outline"
				size="sm"
				disabled={bulkBusy}
				onClick={() => bulk((id) => api.muteIssue(id))}
			>
				<EyeOff className="size-3.5" />
				{m.issue_mute()}
			</Button>
			<Button
				variant="outline"
				size="sm"
				disabled={bulkBusy}
				onClick={() => bulk((id) => api.unmuteIssue(id))}
			>
				<RotateCcw className="size-3.5" />
				{m.issue_unresolve()}
			</Button>
			{isAdmin && selectedIds.length >= 2 ? (
				<Button
					variant="outline"
					size="sm"
					disabled={bulkBusy}
					onClick={mergeSelected}
				>
					<GitMerge className="size-3.5" />
					{m.issue_merge()}
				</Button>
			) : null}
			<Button
				variant="ghost"
				size="sm"
				disabled={bulkBusy}
				onClick={() => setRowSelection({})}
			>
				<X className="size-3.5" />
				{m.issue_bulk_clear()}
			</Button>
		</div>
	);

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.issues_title() },
				]}
			/>

			<IssuesToolbar
				projectId={projectId}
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
				<IssuesSkeleton />
			) : issues.length === 0 ? (
				<EmptyState
					icon={Bug}
					title={m.issues_empty_title()}
					description={m.issues_empty_desc()}
				/>
			) : (
				<IssuesDataTable
					issues={issues}
					projectId={projectId}
					projectSlug={project?.slug}
					users={users}
					stats={stats}
					trendHours={trendHours}
					onTrendHours={setTrendHours}
					rowSelection={rowSelection}
					onRowSelectionChange={setRowSelection}
					onPriority={changePriority}
					onAssignee={changeAssignee}
					bulkBar={bulkBar}
				/>
			)}
			{next ? (
				<div className="mt-4 grid place-items-center">
					<Button
						variant="outline"
						size="sm"
						onClick={loadMore}
						disabled={loadingMore}
					>
						{loadingMore ? (
							<Spinner className="size-4" />
						) : (
							m.issues_load_more()
						)}
					</Button>
				</div>
			) : null}
		</div>
	);
}

// Loading placeholder mirroring the issues table (header strip + rows) so the
// layout doesn't jump when data arrives.
function IssuesSkeleton() {
	return (
		<div className="overflow-hidden rounded-xl border border-border bg-card shadow-sm">
			<div className="h-11 border-border/60 border-b bg-accent/40" />
			{Array.from({ length: 8 }).map((_, i) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: fixed-length placeholder rows
					key={i}
					className="flex items-center gap-3 border-border/60 border-b px-3 py-3 last:border-b-0"
				>
					<Skeleton className="size-4 rounded-[4px]" />
					<div className="min-w-0 flex-1 space-y-2">
						<Skeleton className="h-3.5 w-2/5" />
						<Skeleton className="h-2.5 w-1/4" />
					</div>
					<Skeleton className="hidden h-3 w-16 sm:block" />
					<Skeleton className="hidden h-6 w-24 lg:block" />
					<Skeleton className="h-3 w-8" />
				</div>
			))}
		</div>
	);
}
