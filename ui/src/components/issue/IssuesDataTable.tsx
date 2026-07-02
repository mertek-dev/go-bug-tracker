import { Link, useNavigate } from "@tanstack/react-router";
import {
	type ColumnDef,
	flexRender,
	getCoreRowModel,
	type OnChangeFn,
	type RowSelectionState,
	useReactTable,
} from "@tanstack/react-table";
import { useWindowVirtualizer } from "@tanstack/react-virtual";
import {
	type ReactNode,
	useLayoutEffect,
	useMemo,
	useRef,
	useState,
} from "react";
import { AssigneePicker } from "#/components/issue/AssigneePicker";
import { IssueTrend } from "#/components/issue/IssueTrend";
import { PlatformBadge } from "#/components/issue/PlatformBadge";
import { PriorityControl } from "#/components/issue/PriorityControl";
import { StatusBadge } from "#/components/issue/StatusBadge";
import { Checkbox } from "#/components/ui/checkbox";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "#/components/ui/table";
import type { Bucket, Issue, User } from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatCompact } from "#/lib/format";
import { isUnread } from "#/lib/seen";
import { levelBarColor } from "#/lib/severity";
import { relativeTime, shortAge } from "#/lib/time";
import { m } from "#/translate/messages.js";

type Priority = "high" | "medium" | "low";
type ColMeta = { cellClass?: string; headClass?: string };

// The issue list as a shadcn Table driven by @tanstack/react-table (core row
// model + row selection). Sorting/filtering/pagination stay server-side (the
// toolbar owns them), so no client models are wired. Rows navigate on click
// except within [data-no-rownav] islands (the select/trend/priority/assignee
// controls); the issue title is a real Link for keyboard + open-in-new-tab.
export function IssuesDataTable({
	issues,
	projectId,
	projectSlug,
	users,
	stats,
	trendHours,
	onTrendHours,
	rowSelection,
	onRowSelectionChange,
	onPriority,
	onAssignee,
	bulkBar,
}: {
	issues: Issue[];
	projectId: string;
	projectSlug?: string;
	users: User[];
	stats: Record<string, Bucket[]>;
	trendHours: number;
	onTrendHours: (h: number) => void;
	rowSelection: RowSelectionState;
	onRowSelectionChange: OnChangeFn<RowSelectionState>;
	onPriority: (id: string, p: Priority) => void;
	onAssignee: (id: string, userId: string | null) => void;
	bulkBar: ReactNode;
}) {
	const navigate = useNavigate();

	const columns = useMemo<ColumnDef<Issue>[]>(
		() => [
			{
				id: "select",
				meta: { cellClass: "w-10", headClass: "w-10" } satisfies ColMeta,
				header: ({ table }) => (
					<div data-no-rownav className="flex justify-center">
						<Checkbox
							aria-label={m.issue_select_all()}
							checked={
								table.getIsAllRowsSelected()
									? true
									: table.getIsSomeRowsSelected()
										? "indeterminate"
										: false
							}
							onCheckedChange={(v) => table.toggleAllRowsSelected(!!v)}
						/>
					</div>
				),
				cell: ({ row }) => {
					const i = row.original;
					const unread = isUnread(i.id, i.last_seen);
					return (
						<div
							data-no-rownav
							className="flex w-10 flex-col items-center justify-center gap-1.5"
						>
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
								checked={row.getIsSelected()}
								onCheckedChange={(v) => row.toggleSelected(!!v)}
								className={cn(
									"shrink-0",
									row.getIsSelected()
										? "visible"
										: "invisible group-hover:visible",
								)}
							/>
						</div>
					);
				},
			},
			{
				id: "issue",
				// max-w-0 makes this the flexible column in a w-full table, so a long
				// title truncates (with min-w-0 on the flex parents) instead of forcing
				// the whole table wider than its container.
				meta: { cellClass: "max-w-0", headClass: "" } satisfies ColMeta,
				header: () => m.issue_col_issue(),
				cell: ({ row }) => {
					const i = row.original;
					const levelBar = levelBarColor(i.level);
					const shortLabel = projectSlug
						? `${projectSlug.toUpperCase()}-${i.short_id}`
						: `#${i.short_id}`;
					return (
						<div className="min-w-0">
							<div className="flex min-w-0 items-center gap-2">
								{levelBar ? (
									<span
										role="img"
										aria-label={i.level}
										className={cn("h-3.5 w-1 shrink-0 rounded-full", levelBar)}
									/>
								) : null}
								<Link
									to="/projects/$projectId/issues/$issueId"
									params={{ projectId, issueId: i.id }}
									onClick={(e) => e.stopPropagation()}
									className="min-w-0 truncate font-medium text-sm hover:underline"
								>
									{i.title}
								</Link>
								{i.status !== "unresolved" ? (
									<span className="shrink-0">
										<StatusBadge status={i.status} />
									</span>
								) : null}
							</div>
							{i.culprit ? (
								<div className="truncate font-mono text-[11px] text-muted-foreground">
									{i.culprit}
								</div>
							) : null}
							<div className="mt-0.5 flex items-center gap-1.5 text-[10px] text-muted-foreground">
								<PlatformBadge platform={i.platform} />
								<span className="truncate font-mono uppercase">
									{shortLabel}
								</span>
							</div>
						</div>
					);
				},
			},
			{
				id: "last_seen",
				meta: {
					cellClass:
						"hidden w-20 text-center text-muted-foreground text-xs sm:table-cell",
					headClass: "hidden w-20 text-center sm:table-cell",
				} satisfies ColMeta,
				header: () => m.issue_col_last_seen(),
				cell: ({ row }) => relativeTime(row.original.last_seen),
			},
			{
				id: "age",
				meta: {
					cellClass:
						"hidden w-12 text-center text-muted-foreground text-xs md:table-cell",
					headClass: "hidden w-12 text-center md:table-cell",
				} satisfies ColMeta,
				header: () => m.issue_col_age(),
				cell: ({ row }) => shortAge(row.original.first_seen),
			},
			{
				id: "trend",
				meta: {
					cellClass: "hidden w-28 lg:table-cell",
					headClass: "hidden w-28 lg:table-cell",
				} satisfies ColMeta,
				header: () => (
					<div className="flex items-center justify-center gap-2">
						<span>{m.issue_col_trend()}</span>
						<span data-no-rownav>
							<TrendToggle hours={trendHours} onChange={onTrendHours} />
						</span>
					</div>
				),
				cell: ({ row }) => (
					<div data-no-rownav>
						<IssueTrend
							buckets={stats[row.original.id] ?? []}
							windowHours={trendHours}
							firstSeen={row.original.first_seen}
						/>
					</div>
				),
			},
			{
				id: "events",
				meta: {
					cellClass: "w-14 text-center",
					headClass: "w-14 text-center",
				} satisfies ColMeta,
				header: () => m.issue_col_events(),
				cell: ({ row }) => (
					<span className="tabular font-medium text-sm">
						{formatCompact(row.original.times_seen)}
					</span>
				),
			},
			{
				id: "users",
				meta: {
					cellClass: "hidden w-14 text-center sm:table-cell",
					headClass: "hidden w-14 text-center sm:table-cell",
				} satisfies ColMeta,
				header: () => m.issue_col_users(),
				cell: ({ row }) => (
					<span className="tabular text-muted-foreground text-sm">
						{formatCompact(row.original.users_seen)}
					</span>
				),
			},
			{
				id: "priority",
				meta: {
					cellClass: "w-16 text-center",
					headClass: "w-16 text-center",
				} satisfies ColMeta,
				header: () => m.issue_col_priority(),
				cell: ({ row }) => (
					<div data-no-rownav className="flex justify-center">
						<PriorityControl
							priority={row.original.priority}
							onChange={(p) => onPriority(row.original.id, p)}
						/>
					</div>
				),
			},
			{
				id: "assignee",
				meta: {
					cellClass: "w-16 text-center",
					headClass: "w-16 text-center",
				} satisfies ColMeta,
				header: () => m.issue_col_assignee(),
				cell: ({ row }) => (
					<div data-no-rownav className="flex justify-center">
						<AssigneePicker
							assigneeId={row.original.assignee_id}
							users={users}
							onChange={(u) => onAssignee(row.original.id, u)}
						/>
					</div>
				),
			},
		],
		[
			projectId,
			projectSlug,
			users,
			stats,
			trendHours,
			onTrendHours,
			onPriority,
			onAssignee,
		],
	);

	const table = useReactTable({
		data: issues,
		columns,
		getRowId: (r) => r.id,
		getCoreRowModel: getCoreRowModel(),
		state: { rowSelection },
		onRowSelectionChange,
		enableRowSelection: true,
	});

	const selectedCount = table.getSelectedRowModel().rows.length;
	const headers = table.getHeaderGroups()[0]?.headers ?? [];
	const rows = table.getRowModel().rows;

	// Window-virtualize the rows against the page scroll: only the visible slice
	// (plus overscan) is mounted, so the DOM stays bounded no matter how many
	// pages "Load more" accumulates. Spacer rows preserve the table's own layout
	// (column widths, sticky-free header) — no fixed-height scroll container.
	const containerRef = useRef<HTMLDivElement>(null);
	const [scrollMargin, setScrollMargin] = useState(0);
	useLayoutEffect(() => {
		if (containerRef.current) setScrollMargin(containerRef.current.offsetTop);
	}, []);
	const virtualizer = useWindowVirtualizer({
		count: rows.length,
		estimateSize: () => 49,
		overscan: 10,
		scrollMargin,
		getItemKey: (i) => rows[i].id,
	});
	const virtualRows = virtualizer.getVirtualItems();
	const padTop = virtualRows.length ? virtualRows[0].start - scrollMargin : 0;
	const padBottom = virtualRows.length
		? virtualizer.getTotalSize() - virtualRows[virtualRows.length - 1].end
		: 0;

	return (
		<div
			ref={containerRef}
			className="overflow-hidden rounded-xl border border-border bg-card shadow-sm"
		>
			<Table>
				<TableHeader>
					<TableRow className="bg-accent/40 hover:bg-accent/40">
						{selectedCount > 0 ? (
							<>
								<TableHead className="w-10">
									<div data-no-rownav className="flex justify-center">
										<Checkbox
											aria-label={m.issue_select_all()}
											checked={
												table.getIsAllRowsSelected()
													? true
													: table.getIsSomeRowsSelected()
														? "indeterminate"
														: false
											}
											onCheckedChange={(v) => table.toggleAllRowsSelected(!!v)}
										/>
									</div>
								</TableHead>
								<TableHead colSpan={columns.length - 1}>
									<div className="animate-[fly-in_160ms_ease-out]">
										{bulkBar}
									</div>
								</TableHead>
							</>
						) : (
							headers.map((h) => (
								<TableHead
									key={h.id}
									className={cn(
										"text-[11px] uppercase tracking-wide",
										(h.column.columnDef.meta as ColMeta | undefined)?.headClass,
									)}
								>
									{h.isPlaceholder
										? null
										: flexRender(h.column.columnDef.header, h.getContext())}
								</TableHead>
							))
						)}
					</TableRow>
				</TableHeader>
				<TableBody>
					{padTop > 0 ? (
						<tr aria-hidden>
							<td colSpan={columns.length} style={{ height: padTop }} />
						</tr>
					) : null}
					{virtualRows.map((vr) => {
						const row = rows[vr.index];
						return (
							<TableRow
								key={row.id}
								data-index={vr.index}
								ref={virtualizer.measureElement}
								data-state={row.getIsSelected() ? "selected" : undefined}
								className="group cursor-pointer"
								onClick={(e) => {
									if ((e.target as HTMLElement).closest("[data-no-rownav]"))
										return;
									navigate({
										to: "/projects/$projectId/issues/$issueId",
										params: { projectId, issueId: row.original.id },
									});
								}}
							>
								{row.getVisibleCells().map((cell) => (
									<TableCell
										key={cell.id}
										className={
											(cell.column.columnDef.meta as ColMeta | undefined)
												?.cellClass
										}
									>
										{flexRender(cell.column.columnDef.cell, cell.getContext())}
									</TableCell>
								))}
							</TableRow>
						);
					})}
					{padBottom > 0 ? (
						<tr aria-hidden>
							<td colSpan={columns.length} style={{ height: padBottom }} />
						</tr>
					) : null}
				</TableBody>
			</Table>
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
				"cursor-pointer rounded-sm px-1 py-0.5 text-[10px]",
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
