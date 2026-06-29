import { createFileRoute } from "@tanstack/react-router";
import {
	Check,
	ChevronDown,
	ChevronLeft,
	ChevronRight,
	ChevronsLeft,
	ChevronsRight,
	Eye,
	EyeOff,
} from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { IssueComments } from "#/components/issue/IssueComments";
import { IssuePeople } from "#/components/issue/IssuePeople";
import { IssueSeriesChart } from "#/components/issue/IssueSeriesChart";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { Sparkline } from "#/components/issue/Sparkline";
import { Stacktrace } from "#/components/issue/Stacktrace";
import { StatusBadge } from "#/components/issue/StatusBadge";
import { SubstatusBadge } from "#/components/issue/SubstatusBadge";
import { TagDistribution } from "#/components/issue/TagDistribution";
import { TraceWaterfall } from "#/components/issue/TraceWaterfall";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import { FullscreenSpinner } from "#/components/ui/spinner";
import {
	ApiError,
	api,
	type Bucket,
	type EventDetail,
	type Issue,
	type IssueTagKey,
	type SentryBreadcrumb,
	type TurningPoint,
	type User,
} from "#/lib/api";
import { cn } from "#/lib/cn";
import {
	contextTitle,
	formatContextValue,
	humanizeKey,
} from "#/lib/contextformat";
import { markSeen } from "#/lib/seen";
import { levelColor } from "#/lib/severity";
import { relativeTime } from "#/lib/time";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/issues/$issueId",
)({
	component: IssueDetailPage,
});

function IssueDetailPage() {
	const { projectId, issueId } = Route.useParams();
	const project = useProject(projectId);
	const [issue, setIssue] = useState<Issue | null>(null);
	const [event, setEvent] = useState<EventDetail | null>(null);
	const [activity, setActivity] = useState<TurningPoint[]>([]);
	const [stats, setStats] = useState<Bucket[]>([]);
	const [tagDist, setTagDist] = useState<IssueTagKey[]>([]);
	const [users, setUsers] = useState<User[]>([]);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);
	useDocumentTitle(issue?.type, project?.name);

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getIssue(issueId)
			.then((i) => {
				if (!active) return;
				setIssue(i);
				markSeen(i.id, i.last_seen); // mark read (clears the list's unread dot)
			})
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		api
			.latestEvent(issueId)
			.then((e) => active && setEvent(e))
			.catch(() => {
				/* no events yet → leave null */
			});
		api
			.issueActivity(issueId)
			.then((a) => active && setActivity(a ?? []))
			.catch(() => {});
		api
			.issueStats(issueId)
			.then((s) => active && setStats(s ?? []))
			.catch(() => {});
		api
			.issueTags(issueId)
			.then((t) => active && setTagDist(t ?? []))
			.catch(() => {});
		api
			.listUsers()
			.then((u) => active && setUsers(u ?? []))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [issueId]);

	async function assign(userID: string) {
		setBusy(true);
		try {
			setIssue(await api.assignIssue(issueId, userID || null));
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy(false);
		}
	}

	async function act(fn: () => Promise<Issue>) {
		setBusy(true);
		try {
			setIssue(await fn());
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy(false);
		}
	}

	// Event-to-event navigation: load a specific event of this issue.
	async function goEvent(eventID?: string) {
		if (!eventID) return;
		try {
			setEvent(await api.getEvent(issueId, eventID));
		} catch {
			/* keep current event */
		}
	}

	if (error && !issue)
		return <div className="p-3 sm:p-4 text-error text-sm">{error}</div>;
	if (!issue) return <FullscreenSpinner />;

	const exceptions = event?.data?.exception?.values ?? [];
	const breadcrumbs = event?.data?.breadcrumbs?.values ?? [];
	const contexts = event?.data?.contexts ?? {};
	const request = event?.data?.request;
	const user = event?.data?.user;
	const sdk = event?.data?.sdk;
	const modules = event?.data?.modules;
	const extra = event?.data?.extra;
	const traceId = (contexts.trace as { trace_id?: string } | undefined)
		?.trace_id;
	const resolved = issue.status === "resolved";
	const ignored = issue.status === "ignored";

	return (
		<div className="p-3 sm:p-4">
			<Breadcrumbs
				items={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name ?? projectId,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: issue.type, mono: true },
				]}
			/>

			<div className="mt-2 flex items-start justify-between gap-4">
				<div className="min-w-0">
					<div className="flex items-center gap-2">
						<SeverityDot level={issue.level} />
						{issue.value ? (
							<span className="truncate font-medium text-fg text-sm">
								{issue.value}
							</span>
						) : null}
						<StatusBadge status={issue.status} />
						<SubstatusBadge substatus={issue.substatus} />
					</div>
					<p className="mt-1 text-muted text-xs">
						{issue.culprit} · <span className="tabular">#{issue.short_id}</span>
					</p>
				</div>
				<div className="flex shrink-0 gap-2">
					<Button
						variant={resolved ? "primary" : "secondary"}
						size="sm"
						disabled={busy}
						onClick={() =>
							act(() =>
								resolved
									? api.unmuteIssue(issue.id)
									: api.resolveIssue(issue.id),
							)
						}
					>
						<Check className="size-4" />
						{m.issue_resolve()}
					</Button>
					{issue.substatus === "new" ? (
						<Button
							variant="ghost"
							size="sm"
							disabled={busy}
							onClick={() => act(() => api.reviewIssue(issue.id))}
						>
							<Check className="size-4" />
							{m.issue_mark_reviewed()}
						</Button>
					) : null}
					{ignored ? (
						<Button
							variant="ghost"
							size="sm"
							disabled={busy}
							onClick={() => act(() => api.unmuteIssue(issue.id))}
						>
							<Eye className="size-4" />
							{m.issue_unarchive()}
						</Button>
					) : (
						<DropdownMenu>
							<DropdownMenuTrigger asChild>
								<Button variant="ghost" size="sm" disabled={busy}>
									<EyeOff className="size-4" />
									{m.issue_archive()}
									<ChevronDown className="size-3.5 text-muted" />
								</Button>
							</DropdownMenuTrigger>
							<DropdownMenuContent align="end">
								<DropdownMenuItem
									onSelect={() => act(() => api.archiveIssue(issue.id))}
								>
									{m.issue_archive_until_escalating()}
								</DropdownMenuItem>
								<DropdownMenuItem
									onSelect={() =>
										act(() => api.archiveIssue(issue.id, { until_count: 10 }))
									}
								>
									{m.issue_archive_until_events({ count: 10 })}
								</DropdownMenuItem>
								<DropdownMenuItem
									onSelect={() =>
										act(() =>
											api.archiveIssue(issue.id, {
												until: new Date(
													Date.now() + 7 * 86_400_000,
												).toISOString(),
											}),
										)
									}
								>
									{m.issue_archive_for_week()}
								</DropdownMenuItem>
								<DropdownMenuItem
									onSelect={() =>
										act(() => api.archiveIssue(issue.id, { forever: true }))
									}
								>
									{m.issue_archive_forever()}
								</DropdownMenuItem>
							</DropdownMenuContent>
						</DropdownMenu>
					)}
					{(() => {
						const assignee = users.find((u) => u.id === issue.assignee_id);
						return assignee ? (
							<UserAvatar
								name={assignee.display_name || assignee.email}
								size={28}
								className="self-center"
							/>
						) : null;
					})()}
					<Select
						aria-label={m.issue_assignee()}
						className="w-40 cursor-pointer"
						disabled={busy}
						value={issue.assignee_id ?? ""}
						onChange={(e) => assign(e.target.value)}
					>
						<option value="">{m.issue_unassigned()}</option>
						{users.map((u) => (
							<option key={u.id} value={u.id}>
								{u.display_name}
							</option>
						))}
					</Select>
				</div>
			</div>

			<IssuePeople issueId={issueId} />

			<Card className="mt-6 flex divide-x divide-border">
				<Stat
					label={m.issue_times_seen()}
					value={issue.times_seen.toLocaleString()}
				/>
				<Stat
					label={m.issue_first_seen()}
					value={relativeTime(issue.first_seen)}
				/>
				<Stat
					label={m.issue_last_seen()}
					value={relativeTime(issue.last_seen)}
				/>
				{stats.length > 0 ? (
					<div className="flex-1 px-4 py-3">
						<div className="text-muted text-xs">{m.issue_volume()}</div>
						<Sparkline buckets={stats} className="mt-1.5" />
					</div>
				) : null}
			</Card>

			<IssueSeriesChart issueId={issueId} />

			<section className="mt-6">
				<div className="mb-3 flex items-center justify-between gap-3">
					<h2 className="font-medium text-sm">{m.issue_stacktrace()}</h2>
					{event?.neighbors && event.neighbors.total > 1 ? (
						<div className="flex items-center gap-1">
							<EventNavButton
								label={m.issue_event_oldest()}
								disabled={!event.neighbors.older_id}
								onClick={() => goEvent(event.neighbors?.oldest_id)}
							>
								<ChevronsLeft className="size-4" />
							</EventNavButton>
							<EventNavButton
								label={m.issue_event_older()}
								disabled={!event.neighbors.older_id}
								onClick={() => goEvent(event.neighbors?.older_id)}
							>
								<ChevronLeft className="size-4" />
							</EventNavButton>
							<span className="px-1 text-muted text-xs tabular-nums">
								{m.issue_event_position({
									index: event.neighbors.index,
									total: event.neighbors.total,
								})}
							</span>
							<EventNavButton
								label={m.issue_event_newer()}
								disabled={!event.neighbors.newer_id}
								onClick={() => goEvent(event.neighbors?.newer_id)}
							>
								<ChevronRight className="size-4" />
							</EventNavButton>
							<EventNavButton
								label={m.issue_event_latest()}
								disabled={!event.neighbors.newer_id}
								onClick={() => goEvent(event.neighbors?.latest_id)}
							>
								<ChevronsRight className="size-4" />
							</EventNavButton>
						</div>
					) : null}
				</div>
				{exceptions.length > 0 ? (
					<Stacktrace exceptions={exceptions} />
				) : (
					<p className="text-muted text-sm">{m.issue_no_event()}</p>
				)}
			</section>

			{tagDist.length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_tags()}</h2>
					<TagDistribution tags={tagDist} />
				</section>
			) : null}

			{breadcrumbs.length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_breadcrumbs()}</h2>
					<ul className="overflow-hidden rounded-md border border-border">
						{breadcrumbs.map((b) => (
							<li
								key={`${b.timestamp ?? ""}-${b.category ?? ""}-${b.message ?? ""}`}
								className={cn(
									"flex items-baseline gap-3 border-border border-b px-3 py-2 text-xs last:border-b-0",
									breadcrumbTint(b.level),
								)}
							>
								<span
									className={cn(
										"size-2 shrink-0 self-center rounded-full bg-current",
										levelColor(b.level || "info"),
									)}
								/>
								<span className="w-24 shrink-0 truncate text-muted">
									{b.category || b.type || "—"}
								</span>
								<span className="min-w-0 flex-1 truncate font-mono text-fg">
									{breadcrumbText(b)}
								</span>
								{b.level ? (
									<span
										className={cn(
											"shrink-0 font-medium uppercase",
											levelColor(b.level || "info"),
										)}
									>
										{b.level}
									</span>
								) : null}
							</li>
						))}
					</ul>
				</section>
			) : null}

			{Object.keys(contexts).length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_context()}</h2>
					<div className="grid gap-3 sm:grid-cols-2">
						{Object.entries(contexts).map(([name, fields]) => (
							<Card key={name} className="p-3">
								<div className="mb-1 font-medium text-xs capitalize">
									{contextTitle(name)}
								</div>
								<dl className="space-y-0.5">
									{Object.entries(fields)
										.filter(([k]) => k !== "type")
										.map(([k, v]) => (
											<div
												key={k}
												className="flex justify-between gap-2 text-xs"
											>
												<dt className="text-muted">{humanizeKey(k)}</dt>
												<dd className="truncate font-mono text-fg">
													{formatContextValue(k, v)}
												</dd>
											</div>
										))}
								</dl>
							</Card>
						))}
					</div>
				</section>
			) : null}

			{traceId ? (
				<TraceWaterfall projectId={projectId} traceId={traceId} />
			) : null}

			{modules && Object.keys(modules).length > 0 ? (
				<PackagesSection modules={modules} />
			) : null}

			{extra && Object.keys(extra).length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">
						{m.issue_additional_data()}
					</h2>
					<Card className="p-3">
						<dl className="space-y-2">
							{Object.entries(extra).map(([k, v]) => (
								<div key={k} className="text-xs">
									<dt className="text-muted">{k}</dt>
									<dd className="mt-0.5 break-words font-mono text-fg">
										{typeof v === "object" && v !== null ? (
											<pre className="overflow-x-auto whitespace-pre-wrap">
												{JSON.stringify(v, null, 2)}
											</pre>
										) : (
											String(v)
										)}
									</dd>
								</div>
							))}
						</dl>
					</Card>
				</section>
			) : null}

			{request || user || sdk ? (
				<section className="mt-6 grid gap-3 sm:grid-cols-2">
					{sdk?.name ? (
						<Card className="p-3">
							<div className="mb-1 font-medium text-xs">{m.issue_sdk()}</div>
							<div className="font-mono text-fg text-xs">
								{sdk.name}
								{sdk.version ? ` ${sdk.version}` : ""}
							</div>
						</Card>
					) : null}
					{request ? (
						<Card className="p-3">
							<div className="mb-1 font-medium text-xs">
								{m.issue_request()}
							</div>
							<div className="break-all font-mono text-fg text-xs">
								{request.method ? `${request.method} ` : ""}
								{request.url}
							</div>
						</Card>
					) : null}
					{user ? (
						<Card className="p-3">
							<div className="mb-1 font-medium text-xs">{m.issue_user()}</div>
							<div className="font-mono text-fg text-xs">
								{user.email ||
									user.username ||
									user.id ||
									user.ip_address ||
									"—"}
							</div>
						</Card>
					) : null}
				</section>
			) : null}

			{activity.length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_activity()}</h2>
					<ul className="space-y-2">
						{activity.map((a) => (
							<li
								key={`${a.kind}-${a.at}`}
								className="flex items-center gap-2 text-sm"
							>
								<span className="size-1.5 rounded-full bg-muted" />
								<span className="text-fg">{activityLabel(a.kind)}</span>
								{a.release ? (
									<span className="text-muted text-xs">in {a.release}</span>
								) : null}
								<span className="ml-auto text-muted text-xs">
									{relativeTime(a.at)}
								</span>
							</li>
						))}
					</ul>
				</section>
			) : null}

			<IssueComments issueId={issueId} />
		</div>
	);
}

function activityLabel(kind: string): string {
	switch (kind) {
		case "first_seen":
			return m.activity_first_seen();
		case "regressed":
			return m.activity_regressed();
		case "resolved":
			return m.activity_resolved();
		case "muted":
			return m.activity_muted();
		case "unmuted":
			return m.activity_unmuted();
		default:
			return kind;
	}
}

function PackagesSection({ modules }: { modules: Record<string, string> }) {
	const [q, setQ] = useState("");
	const entries = Object.entries(modules).sort(([a], [b]) =>
		a.localeCompare(b),
	);
	const filtered = q
		? entries.filter(([n]) => n.toLowerCase().includes(q.toLowerCase()))
		: entries;
	return (
		<section className="mt-6">
			<div className="mb-2 flex items-center justify-between">
				<h2 className="font-medium text-sm">{m.issue_packages()}</h2>
				<span className="text-muted text-xs">{entries.length}</span>
			</div>
			<Card className="p-0">
				<div className="border-border border-b p-2">
					<Input
						value={q}
						onChange={(e) => setQ(e.target.value)}
						placeholder={m.packages_filter()}
						className="h-8"
					/>
				</div>
				<ul className="max-h-72 divide-y divide-border overflow-auto">
					{filtered.map(([name, version]) => (
						<li
							key={name}
							className="flex items-center justify-between gap-3 px-3 py-1.5 font-mono text-xs"
						>
							<span className="truncate text-fg">{name}</span>
							<span className="shrink-0 text-muted">{version}</span>
						</li>
					))}
				</ul>
			</Card>
		</section>
	);
}

// breadcrumbTint adds a faint row background for alert-level breadcrumbs.
function breadcrumbTint(level?: string): string {
	switch (level) {
		case "fatal":
		case "error":
			return "bg-error/5";
		case "warning":
			return "bg-warning/5";
		default:
			return "";
	}
}

// breadcrumbText is the breadcrumb's message, or a compact summary of its data
// (http/navigation breadcrumbs often have no message but carry data).
function breadcrumbText(b: SentryBreadcrumb): string {
	if (b.message) return b.message;
	const d = b.data;
	if (!d) return "";
	const parts: string[] = [];
	if (d.method) parts.push(String(d.method));
	if (d.url) parts.push(String(d.url));
	if (d.status_code) parts.push(String(d.status_code));
	if (!parts.length && d.from !== undefined && d.to !== undefined) {
		parts.push(`${String(d.from)} → ${String(d.to)}`);
	}
	if (parts.length) return parts.join(" ");
	return Object.keys(d)
		.slice(0, 3)
		.map((k) => `${k}=${String(d[k])}`)
		.join("  ");
}

function Stat({ label, value }: { label: string; value: ReactNode }) {
	return (
		<div className="flex-1 px-4 py-3">
			<div className="text-muted text-xs">{label}</div>
			<div className="mt-0.5 font-medium text-sm">{value}</div>
		</div>
	);
}

function EventNavButton({
	label,
	disabled,
	onClick,
	children,
}: {
	label: string;
	disabled?: boolean;
	onClick: () => void;
	children: ReactNode;
}) {
	return (
		<button
			type="button"
			aria-label={label}
			title={label}
			disabled={disabled}
			onClick={onClick}
			className="rounded p-1 text-muted hover:bg-elevated hover:text-fg disabled:cursor-not-allowed disabled:opacity-40"
		>
			{children}
		</button>
	);
}
