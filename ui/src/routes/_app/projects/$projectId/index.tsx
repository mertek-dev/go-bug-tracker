import { createFileRoute, Link } from "@tanstack/react-router";
import { Check, EyeOff, RotateCcw, Settings, X } from "lucide-react";
import { useEffect, useState } from "react";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { StatusBadge } from "#/components/issue/StatusBadge";
import { Card } from "#/components/ui/card";
import { Input } from "#/components/ui/input";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Issue } from "#/lib/api";
import { cn } from "#/lib/cn";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/")({
	component: IssueListPage,
});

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

	// Debounce the search box.
	useEffect(() => {
		const t = setTimeout(() => setQuery(queryInput), 300);
		return () => clearTimeout(t);
	}, [queryInput]);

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

	return (
		<div className="px-6 py-8">
			<header className="mb-5 flex items-center justify-between">
				<h1 className="font-semibold text-lg">{m.issues_title()}</h1>
				<Link
					to="/projects/$projectId/settings"
					params={{ projectId }}
					className="inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border px-3 py-1.5 text-muted text-sm hover:text-fg"
				>
					<Settings className="size-4" />
					{m.issues_view_settings()}
				</Link>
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
				<Card className="grid place-items-center px-6 py-16 text-center">
					<h2 className="font-medium">{m.issues_empty_title()}</h2>
					<p className="mt-1 max-w-sm text-muted text-sm">
						{m.issues_empty_desc()}
					</p>
				</Card>
			) : (
				<>
					{/* Bulk toolbar */}
					<div className="mb-2 flex h-8 items-center gap-3 pl-1">
						<input
							type="checkbox"
							aria-label={m.issue_select_all()}
							checked={allSelected}
							onChange={toggleAll}
							className="size-4 shrink-0 cursor-pointer accent-accent"
						/>
						{selected.size > 0 ? (
							<div className="flex items-center gap-2">
								<span className="text-muted text-sm">
									{m.issue_selected_count({ count: selected.size })}
								</span>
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
							<span className="text-muted text-xs">{m.issue_select_all()}</span>
						)}
					</div>

					<ul className="space-y-2">
						{issues.map((i) => (
							<li key={i.id} className="flex items-center gap-2">
								<input
									type="checkbox"
									aria-label={i.type}
									checked={selected.has(i.id)}
									onChange={() => toggle(i.id)}
									className="ml-1 size-4 shrink-0 cursor-pointer accent-accent"
								/>
								<Link
									to="/projects/$projectId/issues/$issueId"
									params={{ projectId, issueId: i.id }}
									className="block min-w-0 flex-1 cursor-pointer"
								>
									<Card
										className={cn(
											"flex items-center gap-3 px-4 py-3 transition-colors hover:border-accent/50",
											selected.has(i.id) &&
												"border-accent/50 bg-accent-soft/40",
										)}
									>
										<SeverityDot level={i.level} />
										<div className="min-w-0 flex-1">
											<div className="flex items-center gap-2">
												<span className="truncate font-medium font-mono text-sm">
													{i.type}
												</span>
												<StatusBadge status={i.status} />
											</div>
											<div className="truncate text-muted text-xs">
												{i.value || i.culprit}
											</div>
										</div>
										<div className="w-16 shrink-0 text-right">
											<div className="text-[10px] text-muted uppercase tracking-wide">
												{m.issue_events_label()}
											</div>
											<div className="tabular font-medium text-sm">
												{i.times_seen.toLocaleString()}
											</div>
										</div>
										<div className="hidden w-24 shrink-0 text-right sm:block">
											<div className="text-[10px] text-muted uppercase tracking-wide">
												{m.issue_last_seen()}
											</div>
											<div className="text-muted text-sm">
												{relativeTime(i.last_seen)}
											</div>
										</div>
									</Card>
								</Link>
							</li>
						))}
					</ul>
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
				</>
			)}
		</div>
	);
}
