import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft, Check, Eye, EyeOff } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { IssueComments } from "#/components/issue/IssueComments";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { Sparkline } from "#/components/issue/Sparkline";
import { Stacktrace } from "#/components/issue/Stacktrace";
import { StatusBadge } from "#/components/issue/StatusBadge";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Select } from "#/components/ui/select";
import { FullscreenSpinner } from "#/components/ui/spinner";
import {
	ApiError,
	api,
	type Bucket,
	type EventDetail,
	type Issue,
	type TurningPoint,
	type User,
} from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/issues/$issueId",
)({
	component: IssueDetailPage,
});

function IssueDetailPage() {
	const { projectId, issueId } = Route.useParams();
	const [issue, setIssue] = useState<Issue | null>(null);
	const [event, setEvent] = useState<EventDetail | null>(null);
	const [activity, setActivity] = useState<TurningPoint[]>([]);
	const [stats, setStats] = useState<Bucket[]>([]);
	const [users, setUsers] = useState<User[]>([]);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getIssue(issueId)
			.then((i) => active && setIssue(i))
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

	if (error && !issue)
		return <div className="px-6 py-8 text-error text-sm">{error}</div>;
	if (!issue) return <FullscreenSpinner />;

	const exceptions = event?.data?.exception?.values ?? [];
	const tags = event?.data?.tags ?? {};
	const breadcrumbs = event?.data?.breadcrumbs?.values ?? [];
	const contexts = event?.data?.contexts ?? {};
	const request = event?.data?.request;
	const user = event?.data?.user;
	const resolved = issue.status === "resolved";
	const ignored = issue.status === "ignored";

	return (
		<div className="px-6 py-8">
			<Link
				to="/projects/$projectId"
				params={{ projectId }}
				className="mb-4 inline-flex cursor-pointer items-center gap-1 text-muted text-sm hover:text-fg"
			>
				<ArrowLeft className="size-4" />
				{m.issue_back()}
			</Link>

			<div className="flex items-start justify-between gap-4">
				<div className="min-w-0">
					<div className="flex items-center gap-2">
						<SeverityDot level={issue.level} />
						<h1 className="truncate font-mono font-semibold text-lg">
							{issue.type}
						</h1>
						<StatusBadge status={issue.status} />
					</div>
					{issue.value ? (
						<p className="mt-1 text-muted text-sm">{issue.value}</p>
					) : null}
					<p className="mt-0.5 text-muted text-xs">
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
					<Button
						variant="ghost"
						size="sm"
						disabled={busy}
						onClick={() =>
							act(() =>
								ignored ? api.unmuteIssue(issue.id) : api.muteIssue(issue.id),
							)
						}
					>
						{ignored ? (
							<Eye className="size-4" />
						) : (
							<EyeOff className="size-4" />
						)}
						{ignored ? m.issue_unmute() : m.issue_mute()}
					</Button>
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

			<section className="mt-6">
				<h2 className="mb-3 font-medium text-sm">{m.issue_stacktrace()}</h2>
				{exceptions.length > 0 ? (
					<Stacktrace exceptions={exceptions} />
				) : (
					<p className="text-muted text-sm">{m.issue_no_event()}</p>
				)}
			</section>

			{Object.keys(tags).length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_tags()}</h2>
					<div className="flex flex-wrap gap-1.5">
						{Object.entries(tags).map(([k, v]) => (
							<span
								key={k}
								className="rounded border border-border bg-surface px-2 py-1 font-mono text-muted text-xs"
							>
								<span className="text-fg">{k}</span>: {String(v)}
							</span>
						))}
					</div>
				</section>
			) : null}

			{breadcrumbs.length > 0 ? (
				<section className="mt-6">
					<h2 className="mb-2 font-medium text-sm">{m.issue_breadcrumbs()}</h2>
					<ul className="overflow-hidden rounded-md border border-border">
						{breadcrumbs.map((b) => (
							<li
								key={`${b.timestamp ?? ""}-${b.category ?? ""}-${b.message ?? ""}`}
								className="flex items-baseline gap-3 border-border border-b px-3 py-2 text-xs last:border-b-0"
							>
								<span className="w-20 shrink-0 truncate text-muted">
									{b.category || b.type || "—"}
								</span>
								<span className="min-w-0 flex-1 truncate font-mono text-fg">
									{b.message || ""}
								</span>
								{b.level ? (
									<span className="shrink-0 text-muted">{b.level}</span>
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
									{name}
								</div>
								<dl className="space-y-0.5">
									{Object.entries(fields)
										.filter(([k]) => k !== "type")
										.map(([k, v]) => (
											<div
												key={k}
												className="flex justify-between gap-2 text-xs"
											>
												<dt className="text-muted">{k}</dt>
												<dd className="truncate font-mono text-fg">
													{String(v)}
												</dd>
											</div>
										))}
								</dl>
							</Card>
						))}
					</div>
				</section>
			) : null}

			{request || user ? (
				<section className="mt-6 grid gap-3 sm:grid-cols-2">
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

function Stat({ label, value }: { label: string; value: ReactNode }) {
	return (
		<div className="flex-1 px-4 py-3">
			<div className="text-muted text-xs">{label}</div>
			<div className="mt-0.5 font-medium text-sm">{value}</div>
		</div>
	);
}
