import { createFileRoute } from "@tanstack/react-router";
import {
	Bell,
	BellOff,
	Check,
	ChevronDown,
	ChevronLeft,
	ChevronRight,
	ChevronsLeft,
	ChevronsRight,
	Eye,
	EyeOff,
	PanelRight,
	X,
} from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { AssigneePicker } from "#/components/issue/AssigneePicker";
import { BreadcrumbList } from "#/components/issue/BreadcrumbList";
import { EventAttachments } from "#/components/issue/EventAttachments";
import { FeatureFlags, type FlagEval } from "#/components/issue/FeatureFlags";
import { GroupingInfoPanel } from "#/components/issue/GroupingInfo";
import { Highlights } from "#/components/issue/Highlights";
import { IssueComments } from "#/components/issue/IssueComments";
import { IssueFeedback } from "#/components/issue/IssueFeedback";
import { IssuePeople } from "#/components/issue/IssuePeople";
import { IssueSeriesChart } from "#/components/issue/IssueSeriesChart";
import { PriorityControl } from "#/components/issue/PriorityControl";
import { RawEventDialog } from "#/components/issue/RawEventDialog";
import { SimilarIssues } from "#/components/issue/SimilarIssues";
import { Sparkline } from "#/components/issue/Sparkline";
import { Stacktrace } from "#/components/issue/Stacktrace";
import { SuspectCommits } from "#/components/issue/SuspectCommits";
import { SuspectFlags } from "#/components/issue/SuspectFlags";
import { TagDistribution } from "#/components/issue/TagDistribution";
import { TraceWaterfall } from "#/components/issue/TraceWaterfall";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import {
	Drawer,
	DrawerClose,
	DrawerContent,
	DrawerHeader,
	DrawerTitle,
} from "#/components/ui/drawer";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { Input } from "#/components/ui/input";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "#/components/ui/tabs";
import { Tooltip } from "#/components/ui/tooltip";
import {
	ApiError,
	api,
	type Bucket,
	type EventDetail,
	type Issue,
	type IssuePeople as IssuePeopleData,
	type IssueTagKey,
	type TurningPoint,
	type User,
} from "#/lib/api";
import { cn } from "#/lib/cn";
import {
	contextTitle,
	formatContextValue,
	humanizeKey,
	orderContextEntries,
} from "#/lib/contextformat";
import { formatCompact } from "#/lib/format";
import { markSeen } from "#/lib/seen";
import { levelColor } from "#/lib/severity";
import { relativeTime } from "#/lib/time";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useMediaQuery } from "#/lib/useMediaQuery";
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
	const [people, setPeople] = useState<IssuePeopleData | null>(null);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);
	const [subBusy, setSubBusy] = useState(false);
	// On large screens the sidebar is an inline, animated collapsible column
	// (its open state is remembered across issues). On small screens it lives in
	// a Drawer instead, toggled by the same button.
	const isDesktop = useMediaQuery("(min-width: 1024px)");
	const [drawerOpen, setDrawerOpen] = useState(false);
	const [sidebarOpen, setSidebarOpen] = useState(() => {
		try {
			return localStorage.getItem("issue-sidebar-collapsed") !== "1";
		} catch {
			return true;
		}
	});
	useDocumentTitle(issue?.type, project?.name);

	function toggleSidebar() {
		setSidebarOpen((open) => {
			const next = !open;
			try {
				localStorage.setItem("issue-sidebar-collapsed", next ? "0" : "1");
			} catch {
				/* private mode / no storage — keep in-memory only */
			}
			return next;
		});
	}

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
		// Record the view (so the current user appears in seen-by), then load the
		// participants/viewers + subscription state for the sidebar People panel.
		api
			.markIssueSeen(issueId)
			.catch(() => {})
			.then(() => api.issuePeople(issueId))
			.then((p) => active && p && setPeople(p))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [issueId]);

	async function toggleSubscribe() {
		if (!people || subBusy) return;
		setSubBusy(true);
		try {
			await api.setIssueSubscription(issueId, !people.subscribed);
			setPeople(await api.issuePeople(issueId));
		} catch {
			// leave state unchanged on failure
		} finally {
			setSubBusy(false);
		}
	}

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
	// Feature-flag evaluations live in contexts.flags.values ([{flag, result}]);
	// shown in a dedicated panel + excluded from the generic context grid below.
	const flagEvals =
		(contexts.flags as { values?: FlagEval[] } | undefined)?.values ?? [];
	const otherContexts = Object.fromEntries(
		Object.entries(contexts).filter(([k]) => k !== "flags"),
	);
	const resolved = issue.status === "resolved";
	const ignored = issue.status === "ignored";
	// Whether the Context tab has anything to show (contexts / request / user /
	// sdk / packages / extra data / feature flags).
	const hasContext =
		Object.keys(otherContexts).length > 0 ||
		!!request ||
		!!user ||
		!!sdk ||
		(!!modules && Object.keys(modules).length > 0) ||
		(!!extra && Object.keys(extra).length > 0) ||
		flagEvals.length > 0;

	// Sidebar content is shared by the desktop column and the mobile Drawer
	// (only one is mounted at a time, chosen by viewport).
	const sidebarContent = (
		<>
			<section className="mt-6">
				<h2 className="mb-2 font-medium text-sm">{m.issue_details()}</h2>
				<Card className="space-y-3 p-3 text-xs">
					<div>
						<div className="text-muted-foreground">{m.issue_last_seen()}</div>
						<div className="mt-0.5 font-medium text-foreground text-sm">
							{relativeTime(issue.last_seen)}
						</div>
						{issue.last_release ? (
							<div className="mt-0.5 truncate text-muted-foreground">
								{m.issue_in_release({ release: issue.last_release })}
							</div>
						) : null}
					</div>
					<div>
						<div className="text-muted-foreground">{m.issue_first_seen()}</div>
						<div className="mt-0.5 font-medium text-foreground text-sm">
							{relativeTime(issue.first_seen)}
						</div>
						{issue.first_release ? (
							<div className="mt-0.5 truncate text-muted-foreground">
								{m.issue_in_release({ release: issue.first_release })}
							</div>
						) : null}
					</div>
					{stats.length > 0 ? (
						<div className="border-border border-t pt-2.5">
							<div className="text-muted-foreground">{m.issue_volume()}</div>
							<Sparkline buckets={stats} className="mt-1.5" />
						</div>
					) : null}
				</Card>
			</section>

			<IssueComments issueId={issueId} />

			{activity.length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_activity()}</h2>
					<ul className="space-y-2">
						{activity.map((a) => (
							<li
								key={`${a.kind}-${a.at}`}
								className="flex items-center gap-2 text-sm"
							>
								<span className="size-1.5 rounded-full bg-muted-foreground" />
								<span className="text-foreground">{activityLabel(a.kind)}</span>
								{a.release ? (
									<span className="text-muted-foreground text-xs">
										in {a.release}
									</span>
								) : null}
								<span className="ml-auto text-muted-foreground text-xs">
									{relativeTime(a.at)}
								</span>
							</li>
						))}
					</ul>
				</section>
			) : null}

			{people ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_people()}</h2>
					<IssuePeople people={people} />
				</section>
			) : null}

			<IssueFeedback issueId={issueId} />

			<SuspectCommits issueId={issueId} />

			<SuspectFlags issueId={issueId} />

			<SimilarIssues projectId={projectId} issueId={issueId} />
		</>
	);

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

			<header className="mt-3">
				{/* Title + headline stats. Mirrors Sentry's issue header: big type on
				    the left, lifetime Events/Users totals on the right. */}
				<div className="flex items-start justify-between gap-6">
					<div className="min-w-0">
						<h1 className="truncate font-semibold text-foreground text-xl">
							{issue.type}
						</h1>
						{issue.value ? (
							<div className="mt-1 flex items-start gap-2">
								<span
									aria-hidden
									className={cn(
										"mt-1 h-3.5 w-1 shrink-0 rounded-full bg-current",
										levelColor(issue.level),
									)}
								/>
								<span className="min-w-0 truncate text-foreground text-sm">
									{issue.value}
								</span>
							</div>
						) : null}
						<div className="mt-2 flex flex-wrap items-center gap-2 text-muted-foreground text-xs">
							<Badge
								variant="outline"
								className={cn("capitalize", levelColor(issue.level))}
							>
								{issue.level}
							</Badge>
							<Badge variant="secondary">{statusWord(issue)}</Badge>
							{issue.culprit ? (
								<span className="truncate font-mono">{issue.culprit}</span>
							) : null}
							<span className="tabular shrink-0">#{issue.short_id}</span>
						</div>
						{resolved && issue.resolved_in_release ? (
							<div className="mt-1.5">
								<span className="inline-flex items-center gap-1 rounded-full bg-success/10 px-2 py-0.5 font-medium text-success text-xs">
									<Check className="size-3" />
									{m.issue_resolved_in_release({
										release: issue.resolved_in_release,
									})}
								</span>
							</div>
						) : null}
					</div>
					<div className="flex shrink-0 gap-6 text-right">
						<HeaderStat
							label={m.issue_events_total()}
							value={formatCompact(issue.times_seen)}
						/>
						<HeaderStat
							label={m.issue_users()}
							value={formatCompact(issue.users_seen)}
						/>
					</div>
				</div>

				{/* Action bar. Two button variants only: `default` for the primary
				    Resolve action, `secondary` for everything else. Priority +
				    assignee are dedicated controls (not buttons). */}
				<div className="mt-4 flex flex-wrap items-center justify-between gap-3 border-border border-t border-b py-3">
					<div className="flex flex-wrap items-center gap-2">
						{resolved ? (
							<Button
								variant="default"
								size="sm"
								disabled={busy}
								onClick={() => act(() => api.unmuteIssue(issue.id))}
							>
								<Check className="size-4" />
								{m.issue_unresolve()}
							</Button>
						) : (
							// Split button: primary resolve + a caret for "resolve in
							// next release" (both `default` variant — at most two variants).
							<div className="flex items-center">
								<Button
									variant="default"
									size="sm"
									disabled={busy}
									className="rounded-r-none"
									onClick={() => act(() => api.resolveIssue(issue.id))}
								>
									<Check className="size-4" />
									{m.issue_resolve()}
								</Button>
								<DropdownMenu>
									<DropdownMenuTrigger asChild>
										<Button
											variant="default"
											size="sm"
											disabled={busy}
											aria-label={m.issue_resolve_options()}
											className="-ml-px rounded-l-none px-1.5"
										>
											<ChevronDown className="size-3.5" />
										</Button>
									</DropdownMenuTrigger>
									<DropdownMenuContent align="start">
										<DropdownMenuItem
											onSelect={() => act(() => api.resolveIssue(issue.id))}
										>
											{m.issue_resolve()}
										</DropdownMenuItem>
										<DropdownMenuItem
											onSelect={() =>
												act(() =>
													api.resolveIssue(issue.id, { in_next_release: true }),
												)
											}
										>
											{m.issue_resolve_next_release()}
										</DropdownMenuItem>
									</DropdownMenuContent>
								</DropdownMenu>
							</div>
						)}
						{ignored ? (
							<Button
								variant="secondary"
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
									<Button variant="secondary" size="sm" disabled={busy}>
										<EyeOff className="size-4" />
										{m.issue_archive()}
										<ChevronDown className="size-3.5 text-muted-foreground" />
									</Button>
								</DropdownMenuTrigger>
								<DropdownMenuContent align="start">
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
						{people ? (
							<Tooltip
								content={
									people.subscribed ? m.issue_subscribed() : m.issue_subscribe()
								}
							>
								<Button
									variant="secondary"
									size="icon-sm"
									aria-label={
										people.subscribed
											? m.issue_subscribed()
											: m.issue_subscribe()
									}
									aria-pressed={people.subscribed}
									disabled={subBusy}
									onClick={toggleSubscribe}
									className={people.subscribed ? "text-primary" : undefined}
								>
									{people.subscribed ? (
										<Bell className="size-4" />
									) : (
										<BellOff className="size-4" />
									)}
								</Button>
							</Tooltip>
						) : null}
						{issue.substatus === "new" ? (
							<Button
								variant="secondary"
								size="sm"
								disabled={busy}
								onClick={() => act(() => api.reviewIssue(issue.id))}
							>
								<Check className="size-4" />
								{m.issue_mark_reviewed()}
							</Button>
						) : null}
					</div>
					<div className="flex items-center gap-4">
						<div className="flex items-center gap-2">
							<span className="text-muted-foreground text-xs">
								{m.issue_set_priority()}
							</span>
							<PriorityControl
								priority={issue.priority}
								disabled={busy}
								onChange={(p) => act(() => api.setPriority(issue.id, p))}
							/>
						</div>
						<div className="flex items-center gap-2">
							<span className="text-muted-foreground text-xs">
								{m.issue_assignee()}
							</span>
							<AssigneePicker
								assigneeId={issue.assignee_id}
								users={users}
								disabled={busy}
								onChange={(id) => assign(id ?? "")}
							/>
						</div>
						{/* Mobile only: opens the details Drawer. On desktop the toggle is
						    pinned to the sidebar itself (top-left), rendered below. */}
						{!isDesktop ? (
							<Tooltip content={m.issue_sidebar_toggle()}>
								<Button
									variant="secondary"
									size="icon-sm"
									aria-label={m.issue_sidebar_toggle()}
									onClick={() => setDrawerOpen(true)}
								>
									<PanelRight className="size-4" />
								</Button>
							</Tooltip>
						) : null}
					</div>
				</div>
			</header>

			{/* Two columns on large screens: detail content on the left, a Sentry-
			    style metadata/activity sidebar on the right. The sidebar is an inline,
			    width-animated column on desktop and a Drawer on mobile. */}
			<div className={cn("lg:flex", sidebarOpen && "lg:gap-6")}>
				<div className="min-w-0 lg:flex-1">
					<IssueSeriesChart
						issueId={issueId}
						headerClass={!sidebarOpen ? "pr-6" : ""}
					/>

					<Tabs defaultValue="stacktrace" className="mt-6">
						<TabsList>
							<TabsTrigger value="stacktrace">
								{m.issue_stacktrace()}
							</TabsTrigger>
							{breadcrumbs.length > 0 ? (
								<TabsTrigger value="breadcrumbs">
									{m.issue_breadcrumbs()}
								</TabsTrigger>
							) : null}
							{tagDist.length > 0 ? (
								<TabsTrigger value="tags">{m.issue_tags()}</TabsTrigger>
							) : null}
							{hasContext ? (
								<TabsTrigger value="context">{m.issue_context()}</TabsTrigger>
							) : null}
							{event?.grouping ? (
								<TabsTrigger value="grouping">{m.issue_grouping()}</TabsTrigger>
							) : null}
						</TabsList>

						<TabsContent value="stacktrace" className="mt-4 space-y-6">
							{event ? (
								<Highlights
									data={event.data}
									paths={project?.highlights?.paths}
								/>
							) : null}

							<section>
								<div className="mb-3 flex items-center gap-3">
									<h2 className="font-medium text-sm">
										{m.issue_stacktrace()}
									</h2>

									{event ? (
										<RawEventDialog
											data={event.data}
											eventId={event.event_id}
										/>
									) : null}

									<div className="flex items-center gap-2 ml-auto">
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
												<span className="px-1 text-muted-foreground text-xs tabular-nums">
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
								</div>
								{exceptions.length > 0 ? (
									<Stacktrace
										exceptions={exceptions}
										codeMapping={project?.code_mapping}
									/>
								) : (
									<p className="text-muted-foreground text-sm">
										{m.issue_no_event()}
									</p>
								)}
							</section>

							{event?.event_id ? (
								<EventAttachments
									projectId={projectId}
									eventId={event.event_id}
								/>
							) : null}
						</TabsContent>

						<TabsContent value="tags" className="mt-4">
							{tagDist.length > 0 ? <TagDistribution tags={tagDist} /> : null}
						</TabsContent>

						<TabsContent value="grouping" className="mt-4">
							{event?.grouping ? (
								<GroupingInfoPanel grouping={event.grouping} />
							) : null}
						</TabsContent>

						<TabsContent value="breadcrumbs" className="mt-4">
							{breadcrumbs.length > 0 ? (
								<BreadcrumbList breadcrumbs={breadcrumbs} />
							) : null}
						</TabsContent>

						<TabsContent value="context" className="mt-4 space-y-6">
							<FeatureFlags flags={flagEvals} />

							{Object.keys(otherContexts).length > 0 ? (
								<section className="mt-6">
									<h2 className="mb-2 font-medium text-sm">
										{m.issue_context()}
									</h2>
									<div className="grid gap-3 sm:grid-cols-2">
										{orderContextEntries(Object.entries(otherContexts)).map(
											([name, fields]) => (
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
																	<dt className="text-muted-foreground">
																		{humanizeKey(k)}
																	</dt>
																	<dd className="truncate font-mono text-foreground">
																		{formatContextValue(k, v)}
																	</dd>
																</div>
															))}
													</dl>
												</Card>
											),
										)}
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
													<dt className="text-muted-foreground">{k}</dt>
													<dd className="mt-0.5 break-words font-mono text-foreground">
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
											<div className="mb-1 font-medium text-xs">
												{m.issue_sdk()}
											</div>
											<div className="font-mono text-foreground text-xs">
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
											<div className="break-all font-mono text-foreground text-xs">
												{request.method ? `${request.method} ` : ""}
												{request.url}
											</div>
										</Card>
									) : null}
									{user ? (
										<Card className="p-3">
											<div className="mb-1 font-medium text-xs">
												{m.issue_user()}
											</div>
											<div className="font-mono text-foreground text-xs">
												{user.email ||
													user.username ||
													user.id ||
													user.ip_address ||
													"—"}
											</div>
											{user.geo && (user.geo.country_name || user.geo.city) ? (
												<div className="mt-1 text-muted-foreground text-xs">
													{[
														user.geo.city,
														user.geo.region,
														user.geo.country_name,
													]
														.filter(Boolean)
														.join(", ")}
													{user.geo.country_code
														? ` (${user.geo.country_code})`
														: ""}
												</div>
											) : null}
										</Card>
									) : null}
								</section>
							) : null}
						</TabsContent>
					</Tabs>
				</div>

				{/* Desktop: an inline, width-animated collapsible column. Mobile: a
				    Drawer. Only the active one mounts, so the panels fetch once. */}
				{isDesktop ? (
					<div className="flex shrink-0 relative">
						{/* Toggle pinned to the sidebar's top-left, always visible (sits
						    outside the collapsing panel so it survives the width animation). */}
						<Tooltip content={m.issue_sidebar_toggle()}>
							<Button
								variant="secondary"
								size="icon-sm"
								aria-label={m.issue_sidebar_toggle()}
								aria-pressed={sidebarOpen}
								onClick={toggleSidebar}
								className="shrink-0 self-start absolute top-6 -left-4"
							>
								<PanelRight className="size-4" />
							</Button>
						</Tooltip>
						<aside
							className={cn(
								"overflow-hidden transition-all duration-300 ease-in-out",
								sidebarOpen ? "w-[22rem] opacity-100" : "w-0 opacity-0",
							)}
							aria-hidden={!sidebarOpen}
						>
							<div className="h-full w-[22rem] border-border border-l pb-10 pl-6 [&>:first-child]:mt-0">
								{sidebarContent}
							</div>
						</aside>
					</div>
				) : (
					<Drawer
						direction="right"
						open={drawerOpen}
						onOpenChange={setDrawerOpen}
					>
						<DrawerContent>
							<DrawerHeader>
								<DrawerTitle className="font-medium text-foreground text-sm">
									{m.issue_details()}
								</DrawerTitle>
								<DrawerClose asChild>
									<Button
										variant="ghost"
										size="icon-sm"
										aria-label={m.common_close()}
									>
										<X className="size-4" />
									</Button>
								</DrawerClose>
							</DrawerHeader>
							<div className="min-h-0 flex-1 overflow-y-auto px-4 pb-6">
								{sidebarContent}
							</div>
						</DrawerContent>
					</Drawer>
				)}
			</div>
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
				<span className="text-muted-foreground text-xs">{entries.length}</span>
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
							<span className="truncate text-foreground">{name}</span>
							<span className="shrink-0 text-muted-foreground">{version}</span>
						</li>
					))}
				</ul>
			</Card>
		</section>
	);
}

// Single word describing the issue's current triage state, for the header
// metadata line (Sentry shows "Ongoing", "New", "Resolved", "Archived", …).
function statusWord(issue: Issue): string {
	if (issue.status === "resolved") return m.issue_status_resolved();
	if (issue.status === "ignored") {
		switch (issue.substatus) {
			case "archived_until_escalating":
				return m.substatus_archived_until_escalating();
			case "archived_until_condition_met":
				return m.substatus_archived_until_condition();
			case "archived_forever":
				return m.substatus_archived_forever();
			default:
				return m.issue_status_ignored();
		}
	}
	switch (issue.substatus) {
		case "new":
			return m.substatus_new();
		case "regressed":
			return m.substatus_regressed();
		case "escalating":
			return m.substatus_escalating();
		default:
			return m.issue_status_ongoing();
	}
}

// A headline metric in the issue header (Events total / Users).
function HeaderStat({ label, value }: { label: string; value: string }) {
	return (
		<div>
			<div className="text-muted-foreground text-xs">{label}</div>
			<div className="mt-0.5 font-semibold text-foreground text-lg tabular">
				{value}
			</div>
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
		<Tooltip content={label}>
			<Button
				variant="ghost"
				size="sm"
				aria-label={label}
				disabled={disabled}
				onClick={onClick}
				className="size-7 px-0"
			>
				{children}
			</Button>
		</Tooltip>
	);
}
