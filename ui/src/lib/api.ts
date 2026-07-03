import { clientEnv } from "#/env";

// Resource types (mirror docs/openapi.yaml).
export interface User {
	id: string;
	email: string;
	display_name: string;
	role: "admin" | "member";
	totp_enabled?: boolean;
	locale?: string;
}

export interface ApiToken {
	id: string;
	name: string;
	scopes: string[];
	created_at: string;
	last_used_at?: string;
}

/** Organization auth token (org-scoped, not tied to a user). */
export type OrgToken = ApiToken;

export interface ProjectKey {
	id: string;
	sentry_key: string;
	label: string;
	dsn: string;
	is_active: boolean;
}

export interface Team {
	id: string;
	name: string;
	slug: string;
	project_count?: number;
}

export interface Release {
	id: string;
	version: string;
	first_event_at?: string;
	last_event_at?: string;
	event_count: number;
	new_issue_count: number;
	created_at: string;
	total_sessions: number;
	crashed_sessions: number;
	crash_free_sessions?: number;
	adoption?: number;
	total_users: number;
	crashed_users: number;
	crash_free_users?: number;
}

export interface Deploy {
	id: string;
	release: string;
	environment: string;
	name?: string;
	url?: string;
	date_started?: string;
	date_finished?: string;
	created_at: string;
}

export interface TxStat {
	transaction: string;
	op?: string;
	count: number;
	avg_ms: number;
	p50: number;
	p75: number;
	p95: number;
	p99: number;
	tpm: number;
}

export interface DashboardSummary {
	events: number;
	new_issues: number;
	unresolved_issues: number;
	crash_free_sessions: number; // -1 = no session data
	sessions: number;
	p95_ms: number;
	tpm: number;
	transactions: number;
	uptime_pct: number; // -1 = no uptime checks
}

export interface DashboardSlot {
	start_ms: number;
	count: number;
}

export interface DashboardCrashPoint {
	start_ms: number;
	sessions: number;
	crashed: number;
	pct: number; // -1 = no sessions in bucket
}

export interface DashboardTopIssue {
	id: string;
	short_id: number;
	project_id: string;
	type: string;
	value: string;
	level: string;
	status: string;
	count: number;
}

export interface DashboardTopTxn {
	project_id: string;
	transaction: string;
	op: string;
	count: number;
	p95: number;
	tpm: number;
}

export interface DashboardProjectRow {
	project_id: string;
	name: string;
	slug: string;
	events: number;
	unresolved_issues: number;
	crash_free_sessions: number;
}

export interface Dashboard {
	since: number;
	until: number;
	granularity: "hour" | "day";
	summary: DashboardSummary;
	volume: DashboardSlot[];
	crash_free: DashboardCrashPoint[];
	top_issues: DashboardTopIssue[];
	top_txns: DashboardTopTxn[];
	projects?: DashboardProjectRow[];
}

export type WidgetType =
	| "kpi"
	| "event_volume"
	| "crash_free"
	| "top_issues"
	| "top_txns"
	| "projects";

export interface DashboardWidget {
	id: string;
	type: WidgetType;
	title: string;
	width: "half" | "full";
	config: Record<string, unknown>;
	position: number;
}

// WidgetInput is the shape sent on save (no id/position — the server assigns
// order from array index and mints ids).
export interface WidgetInput {
	type: WidgetType;
	title: string;
	width: "half" | "full";
	config: Record<string, unknown>;
}

export interface SavedDashboard {
	id: string;
	project_id?: string;
	name: string;
	position: number;
	created_at: string;
	updated_at: string;
	widgets: DashboardWidget[];
}

export interface AuditEntry {
	id: string;
	actor_email: string;
	action: string;
	target_type?: string;
	target_id?: string;
	detail?: string;
	ip?: string;
	created_at: string;
}

export type AlertChannelType = "email" | "webhook" | "slack";

export interface AlertChannel {
	id: string;
	type: AlertChannelType;
	name: string;
	enabled: boolean;
	config: Record<string, unknown>;
	created_at: string;
	updated_at: string;
}

export interface AlertChannelInput {
	type: AlertChannelType;
	name: string;
	enabled: boolean;
	config: Record<string, unknown>;
}

export type AlertTrigger =
	| "new_issue"
	| "regression"
	| "unmute"
	| "volume_spike"
	| "monitor_fail";

export interface AlertRule {
	id: string;
	name: string;
	trigger: AlertTrigger;
	enabled: boolean;
	environment: string;
	min_level: string;
	threshold_count: number;
	threshold_window: number;
	rate_limit_minutes: number;
	channel_ids: string[];
	created_at: string;
}

export interface AlertRuleInput {
	name: string;
	trigger: AlertTrigger;
	enabled: boolean;
	environment: string;
	min_level: string;
	threshold_count: number;
	threshold_window: number;
	rate_limit_minutes: number;
	channel_ids: string[];
}

export interface AlertDelivery {
	id: string;
	rule_id?: string;
	channel_id?: string;
	channel_type: string;
	trigger: string;
	target?: string;
	subject: string;
	status: "pending" | "sent" | "failed";
	attempts: number;
	error?: string;
	created_at: string;
	delivered_at?: string;
}

export interface TraceSpan {
	span_id: string;
	parent_span_id?: string;
	op?: string;
	description?: string;
	status?: string;
	start_ms: number;
	end_ms: number;
	duration_ms: number;
	is_transaction: boolean;
	transaction?: string;
}

export interface TraceErrorRef {
	event_id: string;
	issue_id: string;
	type: string;
	value?: string;
	level: string;
}

export interface TraceData {
	trace_id: string;
	spans: TraceSpan[];
	errors: TraceErrorRef[];
}

export interface Monitor {
	id: string;
	slug: string;
	name: string;
	type: "cron" | "uptime";
	status: string; // unknown|ok|missed|timeout|error|up|down
	enabled: boolean;
	schedule_type?: string;
	schedule?: string;
	schedule_unit?: string;
	checkin_margin: number;
	max_runtime: number;
	timezone?: string;
	url?: string;
	method?: string;
	interval_seconds: number;
	timeout_ms: number;
	expected_status: number;
	headers?: Record<string, string>;
	auth_type?: string;
	auth_username?: string;
	has_auth_secret?: boolean;
	last_check_at?: string;
	next_expected_at?: string;
	last_duration_ms: number;
	created_at: string;
}

export interface UptimeDay {
	date: string;
	status: "up" | "degraded" | "down" | "nodata";
	uptime_pct: number;
	total: number;
}

export interface MonitorUptime {
	uptime_pct: number;
	buckets: UptimeDay[];
}

export interface CheckIn {
	id: string;
	check_in_id?: string;
	status: string;
	duration_ms: number;
	environment?: string;
	expected_at?: string;
	created_at: string;
}

export interface UptimeResult {
	id: string;
	status: "up" | "down";
	status_code: number;
	latency_ms: number;
	error?: string;
	checked_at: string;
}

export interface ProfileSummary {
	id: string;
	event_id: string;
	trace_id?: string;
	transaction_id?: string;
	transaction?: string;
	duration_ms: number;
	sample_count: number;
	thread_count: number;
	environment?: string;
	release?: string;
	platform?: string;
	received_at: number;
}

export interface FlameNode {
	name: string;
	file?: string;
	line?: number;
	in_app: boolean;
	value: number;
	self: number;
	children?: FlameNode[];
}

export interface FlameThread {
	id: string;
	name: string;
	sample_count: number;
}

export interface Flamegraph {
	thread_id: string;
	sample_count: number;
	threads: FlameThread[];
	root: FlameNode;
}

export interface ProfileDetail extends ProfileSummary {
	flamegraph: Flamegraph;
}

export interface ProfileTransaction {
	transaction: string;
	profile_count: number;
	sample_count: number;
	avg_duration_ms: number;
	last_received: number;
}

export interface AggregateFlamegraph {
	transaction: string;
	profile_count: number;
	sample_count: number;
	truncated: boolean;
	root: FlameNode;
}

export interface SavedSearch {
	id: string;
	name: string;
	query?: string;
	status?: string;
	environment?: string;
	period_days: number;
	period_minutes?: number;
	sort?: string;
	created_at: string;
}

export interface OrgSettings {
	name: string;
	default_retention_max_events: number;
	updated_at: string;
}

export interface InboundFilters {
	crawlers?: boolean;
	legacy_browsers?: boolean;
	localhost?: boolean;
	releases?: string[];
	messages?: string[];
}

export interface FingerprintRule {
	type?: string;
	value?: string;
	transaction?: string;
	fingerprint: string[];
}

export interface GroupingConfig {
	rules?: FingerprintRule[];
	parameterize_message?: boolean;
}

export interface CodeMapping {
	provider?: "github" | "gitlab" | "";
	repo_url?: string;
	branch?: string;
	path_prefix?: string;
}

// Highlights: curated event field paths surfaced atop an issue's event detail.
// Empty paths means "use the built-in defaults".
export interface Highlights {
	paths?: string[];
}

export interface Project {
	id: string;
	project_number: number;
	team_id: string;
	slug: string;
	name: string;
	platform: string;
	issue_count: number;
	retention_max_events: number;
	scrub_defaults: boolean;
	scrub_fields: string[];
	scrub_regexes: string[];
	inbound_filters: InboundFilters;
	grouping_config: GroupingConfig;
	code_mapping: CodeMapping;
	highlights: Highlights;
	keys?: ProjectKey[];
	created_at: string;
	/** Set only when scheduled for deletion; purge_at is when data is hard-deleted. */
	pending_delete_at?: string;
	purge_at?: string;
}

// Triage substatus. Unresolved issues are new→ongoing or regressed/escalating;
// archived (ignored) issues carry their auto-reopen condition.
export type Substatus =
	| "new"
	| "ongoing"
	| "regressed"
	| "escalating"
	| "archived_until_escalating"
	| "archived_until_condition_met"
	| "archived_forever";

export interface ArchiveOpts {
	until?: string;
	until_count?: number;
	forever?: boolean;
}

export interface Issue {
	id: string;
	short_id: number;
	title: string;
	type: string;
	value: string;
	culprit: string;
	level: string;
	priority: "high" | "medium" | "low";
	platform?: string;
	status: "unresolved" | "resolved" | "ignored";
	substatus?: Substatus;
	archive_until_count?: number;
	is_muted: boolean;
	assignee_id?: string;
	times_seen: number;
	users_seen: number;
	first_seen: string;
	last_seen: string;
	first_release?: string;
	last_release?: string;
	resolved_in_release?: string;
}

// Raw Sentry event payload — loosely typed; we render whatever is present.
export interface SentryFrame {
	filename?: string;
	abs_path?: string;
	module?: string;
	function?: string;
	lineno?: number;
	colno?: number;
	in_app?: boolean;
	context_line?: string;
	pre_context?: string[];
	post_context?: string[];
	resolved?: boolean;
	// Local variables captured at this frame (when the SDK sends them).
	vars?: Record<string, unknown>;
}
export interface SentryException {
	type?: string;
	value?: string;
	stacktrace?: { frames?: SentryFrame[] };
}
export interface SentryBreadcrumb {
	timestamp?: number | string;
	type?: string;
	category?: string;
	level?: string;
	message?: string;
	data?: Record<string, unknown>;
}
export interface SentryEventData {
	platform?: string;
	transaction?: string;
	environment?: string;
	release?: string;
	exception?: { values?: SentryException[] };
	breadcrumbs?: { values?: SentryBreadcrumb[] };
	contexts?: Record<string, Record<string, unknown>>;
	request?: { url?: string; method?: string };
	user?: {
		id?: string;
		email?: string;
		username?: string;
		ip_address?: string;
		geo?: {
			country_code?: string;
			country_name?: string;
			region?: string;
			city?: string;
		};
	};
	tags?: Record<string, string>;
	sdk?: { name?: string; version?: string };
	modules?: Record<string, string>;
	extra?: Record<string, unknown>;
	server_name?: string;
	[k: string]: unknown;
}
export interface EventNeighbors {
	older_id?: string;
	newer_id?: string;
	oldest_id?: string;
	latest_id?: string;
	index: number;
	total: number;
}

export interface GroupingComponent {
	name: string;
	value: string;
}

export interface GroupingInfo {
	method: "default" | "custom_fingerprint" | "synthetic" | "fingerprint_rule";
	hash: string;
	key: string;
	type: string;
	value: string;
	transaction: string;
	fingerprint?: string[];
	components: GroupingComponent[];
}

export interface Feedback {
	id: string;
	event_id: string;
	name: string;
	email: string;
	comments: string;
	issue_id?: string;
	issue_title?: string;
	created_at: string;
}

export interface SuspectFlag {
	flag: string;
	old_result: string;
	new_result: string;
	changed_at: string;
}

export interface SuspectCommit {
	sha: string;
	author_name: string;
	author_email: string;
	message: string;
	matched_files: string[];
}

export interface EventAttachment {
	id: string;
	name: string;
	content_type: string;
	attachment_type: string;
	size: number;
	created_at: string;
}

// attachmentUrl is the same-origin download URL for an attachment (used directly
// as an <img>/<a> source; the session cookie authenticates it).
export function attachmentUrl(projectId: string, attId: string): string {
	return `${clientEnv.apiBaseUrl}/api/_/projects/${projectId}/attachments/${attId}`;
}

export interface EventDetail {
	id: string;
	event_id: string;
	issue_id: string;
	timestamp: string;
	level: string;
	platform: string;
	environment?: string;
	release?: string;
	data: SentryEventData;
	neighbors?: EventNeighbors;
	grouping?: GroupingInfo;
}

export interface TurningPoint {
	kind: string;
	release?: string;
	at: string;
}

export interface IssueSeriesPoint {
	start_ms: number;
	events: number;
	users: number;
}

export interface IssueSeries {
	granularity: "hour" | "day";
	points: IssueSeriesPoint[];
}

export interface IssueTagValue {
	value: string;
	count: number;
	pct: number;
}

export interface IssueTagKey {
	key: string;
	total: number;
	unique: number;
	values: IssueTagValue[];
}

export interface Bucket {
	ts: string;
	count: number;
}

export interface Comment {
	id: string;
	issue_id: string;
	user_id: string;
	author_name: string;
	body: string;
	created_at: string;
}

// A viewer (seen-by) or participant (subscriber) on an issue.
export interface Person {
	user_id: string;
	display_name: string;
	email: string;
	reason?: "assigned" | "commented" | "mentioned" | "manual";
	last_seen?: string;
}

export interface IssuePeople {
	viewers: Person[];
	participants: Person[];
	subscribed: boolean;
}

export interface Member {
	id: string;
	email: string;
	display_name: string;
	role: "admin" | "member";
	is_active: boolean;
	created_at: string;
}

export interface Invitation {
	id: string;
	email: string;
	role: "admin" | "member";
	token: string;
	created_at: string;
	expires_at: string;
}

export interface Session {
	id: string;
	created_at: string;
	expires_at: string;
	user_agent?: string;
	ip?: string;
	current: boolean;
}

export interface Artifact {
	id: string;
	release: string;
	name: string;
	type: "minified" | "sourcemap";
	size: number;
	created_at: string;
}

/** Per-release summary of a project's uploaded source-map artifacts. */
export interface ArtifactRelease {
	release: string;
	count: number;
	total_size: number;
	updated_at: string;
}

/** Error carrying the API envelope's stable code + HTTP status. */
export class ApiError extends Error {
	readonly status: number;
	readonly code: string;
	constructor(status: number, code: string, message: string) {
		super(message);
		this.name = "ApiError";
		this.status = status;
		this.code = code;
	}
}

function getCookie(name: string): string | undefined {
	const match = document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`));
	return match ? decodeURIComponent(match[1]) : undefined;
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

async function call(
	method: Method,
	path: string,
	body?: unknown,
): Promise<unknown> {
	const headers: Record<string, string> = {};
	if (body !== undefined) headers["Content-Type"] = "application/json";
	if (method !== "GET") {
		const csrf = getCookie("csrf_");
		if (csrf) headers["X-Csrf-Token"] = csrf;
	}

	const res = await fetch(`${clientEnv.apiBaseUrl}/api/_${path}`, {
		method,
		headers,
		credentials: "same-origin",
		body: body !== undefined ? JSON.stringify(body) : undefined,
	});

	if (res.status === 204) return null;

	let json: unknown = null;
	try {
		json = await res.json();
	} catch {
		/* empty/non-JSON body */
	}

	if (!res.ok) {
		const err = (json as { error?: { code?: string; message?: string } } | null)
			?.error;
		throw new ApiError(
			res.status,
			err?.code ?? "error",
			err?.message ?? "Request failed",
		);
	}
	return json;
}

async function request<T>(
	method: Method,
	path: string,
	body?: unknown,
): Promise<T> {
	const json = await call(method, path, body);
	return (json as { data?: T } | null)?.data as T;
}

/** A page of list results plus the cursor for the next page. */
export interface Page<T> {
	data: T[];
	next: string | null;
}

async function requestPage<T>(path: string): Promise<Page<T>> {
	const json = (await call("GET", path)) as {
		data?: T[];
		meta?: { page?: { next?: string | null } };
	} | null;
	return { data: json?.data ?? [], next: json?.meta?.page?.next ?? null };
}

export const api = {
	setupStatus: () => request<{ needs_setup: boolean }>("GET", "/setup/status"),
	setup: (b: { email: string; password: string; display_name?: string }) =>
		request<User>("POST", "/setup", b),
	login: (b: { email: string; password: string; totp_code?: string }) =>
		request<User>("POST", "/auth/login", b),
	logout: () => request<void>("POST", "/auth/logout"),
	me: () => request<User>("GET", "/auth/me"),

	forgotPassword: (email: string) =>
		request<{ ok: boolean }>("POST", "/auth/forgot-password", { email }),
	checkResetToken: (token: string) =>
		request<{ ok: boolean }>(
			"GET",
			`/auth/reset-password/${encodeURIComponent(token)}`,
		),
	resetPassword: (token: string, password: string) =>
		request<{ ok: boolean }>("POST", "/auth/reset-password", {
			token,
			password,
		}),

	updateProfile: (b: { display_name: string; email: string }) =>
		request<User>("PATCH", "/account/profile", b),
	setLocale: (locale: string) =>
		request<User>("POST", "/account/locale", { locale }),
	changePassword: (b: { current_password: string; new_password: string }) =>
		request<void>("POST", "/account/password", b),
	listSessions: () => request<Session[]>("GET", "/account/sessions"),
	revokeSession: (id: string) =>
		request<void>("DELETE", `/account/sessions/${id}`),

	begin2FA: () =>
		request<{ secret: string; otpauth_url: string; qr_png?: string }>(
			"POST",
			"/account/2fa/begin",
		),
	enable2FA: (code: string) =>
		request<{ recovery_codes: string[] }>("POST", "/account/2fa/enable", {
			code,
		}),
	disable2FA: (code: string) =>
		request<void>("POST", "/account/2fa/disable", { code }),
	recoveryStatus: () =>
		request<{ remaining: number }>("GET", "/account/2fa/recovery-codes"),
	regenerateRecoveryCodes: () =>
		request<{ recovery_codes: string[] }>(
			"POST",
			"/account/2fa/recovery-codes",
		),
	listTokens: () => request<ApiToken[]>("GET", "/account/tokens"),
	createToken: (name: string, scopes: string[]) =>
		request<ApiToken & { token: string }>("POST", "/account/tokens", {
			name,
			scopes,
		}),
	revokeToken: (id: string) => request<void>("DELETE", `/account/tokens/${id}`),

	listOrgTokens: () => request<OrgToken[]>("GET", "/org-tokens"),
	createOrgToken: (name: string, scopes: string[]) =>
		request<OrgToken & { token: string }>("POST", "/org-tokens", {
			name,
			scopes,
		}),
	revokeOrgToken: (id: string) => request<void>("DELETE", `/org-tokens/${id}`),

	listMembers: () => request<Member[]>("GET", "/members/"),
	inviteMember: (b: { email: string; role: string }) =>
		request<Invitation>("POST", "/members/invite", b),
	listInvitations: () => request<Invitation[]>("GET", "/members/invites"),
	revokeInvitation: (id: string) =>
		request<void>("DELETE", `/members/invites/${id}`),
	updateMember: (id: string, b: { role?: string; is_active?: boolean }) =>
		request<Member>("PATCH", `/members/${id}`, b),
	removeMember: (id: string) => request<void>("DELETE", `/members/${id}`),
	getInvite: (token: string) =>
		request<{ email: string; role: string }>("GET", `/invites/${token}`),
	acceptInvite: (
		token: string,
		b: { display_name: string; password: string },
	) => request<User>("POST", `/invites/${token}/accept`, b),

	listTeams: () => request<Team[]>("GET", "/teams/"),
	createTeam: (b: { name: string; slug?: string }) =>
		request<Team>("POST", "/teams/", b),
	updateTeam: (id: string, b: { name: string; slug?: string }) =>
		request<Team>("PATCH", `/teams/${id}`, b),
	deleteTeam: (id: string) => request<void>("DELETE", `/teams/${id}`),
	listTeamMembers: (id: string) =>
		request<{ user_ids: string[] }>("GET", `/teams/${id}/members`),
	setTeamMembers: (id: string, userIds: string[]) =>
		request<{ user_ids: string[] }>("PUT", `/teams/${id}/members`, {
			user_ids: userIds,
		}),

	getOrg: () => request<OrgSettings>("GET", "/org/"),
	updateOrg: (b: { name: string; default_retention_max_events: number }) =>
		request<OrgSettings>("PUT", "/org/", b),

	listUsers: () => request<User[]>("GET", "/users"),

	listProjects: () => request<Project[]>("GET", "/projects/"),
	createProject: (b: {
		name: string;
		platform?: string;
		slug?: string;
		team_id?: string;
	}) => request<Project>("POST", "/projects/", b),
	getProject: (id: string) => request<Project>("GET", `/projects/${id}`),
	listPendingDeleteProjects: () =>
		request<Project[]>("GET", "/projects/pending-delete"),
	deleteProject: (id: string) => request<Project>("DELETE", `/projects/${id}`),
	restoreProject: (id: string) =>
		request<Project>("POST", `/projects/${id}/restore`),
	updateProjectTeam: (id: string, teamID: string) =>
		request<Project>("PATCH", `/projects/${id}`, { team_id: teamID }),
	updateProject: (
		id: string,
		b: {
			name?: string;
			slug?: string;
			platform?: string;
			scrub?: { defaults: boolean; fields: string[]; regexes: string[] };
			inbound_filters?: InboundFilters;
			grouping_config?: GroupingConfig;
			code_mapping?: CodeMapping;
			highlights?: Highlights;
		},
	) => request<Project>("PATCH", `/projects/${id}`, b),
	listArtifactReleases: (projectID: string) =>
		request<ArtifactRelease[]>(
			"GET",
			`/projects/${projectID}/artifact-releases`,
		),
	listArtifacts: (projectID: string, release: string) =>
		request<Artifact[]>(
			"GET",
			`/projects/${projectID}/artifacts?release=${encodeURIComponent(release)}`,
		),
	uploadArtifact: (
		projectID: string,
		b: { release: string; name: string; type: string; content_base64: string },
	) => request<Artifact>("POST", `/projects/${projectID}/artifacts`, b),
	uploadArtifactBundle: (
		projectID: string,
		b: { release: string; content_base64: string },
	) =>
		request<{ uploaded: number; skipped: number; artifacts: Artifact[] }>(
			"POST",
			`/projects/${projectID}/artifact-bundle`,
			b,
		),
	deleteArtifact: (projectID: string, id: string) =>
		request<void>("DELETE", `/projects/${projectID}/artifacts/${id}`),
	/** Direct (session-authenticated) download URLs — used as anchor hrefs. */
	artifactDownloadUrl: (projectID: string, id: string) =>
		`${clientEnv.apiBaseUrl}/api/_/projects/${projectID}/artifacts/${id}/download`,
	releaseBundleUrl: (projectID: string, release: string) =>
		`${clientEnv.apiBaseUrl}/api/_/projects/${projectID}/artifact-bundle?release=${encodeURIComponent(release)}`,

	listIssues: (
		projectID: string,
		params?: {
			status?: string;
			query?: string;
			cursor?: string;
			regressed_in?: string;
			environment?: string;
			priority?: string;
			min_users?: number;
			period_days?: number;
			since?: number;
			until?: number;
			sort?: string;
		},
	) => {
		const q = new URLSearchParams();
		if (params?.status) q.set("status", params.status);
		if (params?.query) q.set("query", params.query);
		if (params?.cursor) q.set("cursor", params.cursor);
		if (params?.regressed_in) q.set("regressed_in", params.regressed_in);
		if (params?.environment) q.set("environment", params.environment);
		if (params?.priority) q.set("priority", params.priority);
		if (params?.min_users) q.set("min_users", String(params.min_users));
		if (params?.period_days) q.set("period_days", String(params.period_days));
		if (params?.since) q.set("since", String(params.since));
		if (params?.until) q.set("until", String(params.until));
		if (params?.sort) q.set("sort", params.sort);
		const qs = q.toString();
		return requestPage<Issue>(
			`/projects/${projectID}/issues${qs ? `?${qs}` : ""}`,
		);
	},
	listEnvironments: (projectID: string) =>
		request<string[]>("GET", `/projects/${projectID}/environments`),
	listSavedSearches: (projectID: string) =>
		request<SavedSearch[]>("GET", `/projects/${projectID}/saved-searches`),
	createSavedSearch: (
		projectID: string,
		b: {
			name: string;
			query?: string;
			status?: string;
			environment?: string;
			period_days?: number;
			period_minutes?: number;
			sort?: string;
		},
	) => request<SavedSearch>("POST", `/projects/${projectID}/saved-searches`, b),
	deleteSavedSearch: (id: string) =>
		request<void>("DELETE", `/saved-searches/${id}`),
	listDeploys: (releaseID: string) =>
		request<Deploy[]>("GET", `/releases/${releaseID}/deploys`),
	createDeploy: (
		releaseID: string,
		b: {
			environment: string;
			name?: string;
			url?: string;
			date_started?: string;
			date_finished?: string;
		},
	) => request<Deploy>("POST", `/releases/${releaseID}/deploys`, b),
	getDashboard: (
		projectID: string,
		opts?: { since?: number; until?: number },
	) => {
		const qs = new URLSearchParams();
		if (opts?.since) qs.set("since", String(Math.round(opts.since)));
		if (opts?.until) qs.set("until", String(Math.round(opts.until)));
		const q = qs.toString();
		return request<Dashboard>(
			"GET",
			`/projects/${projectID}/dashboard${q ? `?${q}` : ""}`,
		);
	},
	getGlobalDashboard: (opts?: { since?: number; until?: number }) => {
		const qs = new URLSearchParams();
		if (opts?.since) qs.set("since", String(Math.round(opts.since)));
		if (opts?.until) qs.set("until", String(Math.round(opts.until)));
		const q = qs.toString();
		return request<Dashboard>("GET", `/dashboard${q ? `?${q}` : ""}`);
	},
	listProjectDashboards: (projectID: string) =>
		request<SavedDashboard[]>("GET", `/projects/${projectID}/dashboards`),
	createProjectDashboard: (projectID: string, name: string) =>
		request<SavedDashboard>("POST", `/projects/${projectID}/dashboards`, {
			name,
		}),
	listGlobalDashboards: () => request<SavedDashboard[]>("GET", "/dashboards"),
	createGlobalDashboard: (name: string) =>
		request<SavedDashboard>("POST", "/dashboards", { name }),
	getSavedDashboard: (id: string) =>
		request<SavedDashboard>("GET", `/dashboards/${id}`),
	updateDashboard: (
		id: string,
		body: { name: string; widgets: WidgetInput[] },
	) => request<SavedDashboard>("PATCH", `/dashboards/${id}`, body),
	deleteDashboard: (id: string) => request<void>("DELETE", `/dashboards/${id}`),
	listAlertChannels: (projectID: string) =>
		request<AlertChannel[]>("GET", `/projects/${projectID}/alert-channels`),
	createAlertChannel: (projectID: string, body: AlertChannelInput) =>
		request<AlertChannel>(
			"POST",
			`/projects/${projectID}/alert-channels`,
			body,
		),
	updateAlertChannel: (
		projectID: string,
		id: string,
		body: AlertChannelInput,
	) =>
		request<AlertChannel>(
			"PATCH",
			`/projects/${projectID}/alert-channels/${id}`,
			body,
		),
	deleteAlertChannel: (projectID: string, id: string) =>
		request<void>("DELETE", `/projects/${projectID}/alert-channels/${id}`),
	testAlertChannel: (projectID: string, id: string) =>
		request<{ ok: boolean; error?: string }>(
			"POST",
			`/projects/${projectID}/alert-channels/${id}/test`,
		),
	listAlertRules: (projectID: string) =>
		request<AlertRule[]>("GET", `/projects/${projectID}/alert-rules`),
	createAlertRule: (projectID: string, body: AlertRuleInput) =>
		request<AlertRule>("POST", `/projects/${projectID}/alert-rules`, body),
	updateAlertRule: (projectID: string, id: string, body: AlertRuleInput) =>
		request<AlertRule>(
			"PATCH",
			`/projects/${projectID}/alert-rules/${id}`,
			body,
		),
	deleteAlertRule: (projectID: string, id: string) =>
		request<void>("DELETE", `/projects/${projectID}/alert-rules/${id}`),
	listAlertDeliveries: (projectID: string, limit = 50) =>
		request<AlertDelivery[]>(
			"GET",
			`/projects/${projectID}/alert-deliveries?limit=${limit}`,
		),
	connectSlack: (projectID: string) =>
		request<{ url: string }>("POST", `/projects/${projectID}/slack/connect`),
	listAuditLog: (opts?: { limit?: number; action?: string }) => {
		const q = new URLSearchParams();
		if (opts?.limit) q.set("limit", String(opts.limit));
		if (opts?.action) q.set("action", opts.action);
		const qs = q.toString();
		return request<AuditEntry[]>("GET", `/audit-log${qs ? `?${qs}` : ""}`);
	},
	listReleases: (projectID: string) =>
		request<Release[]>("GET", `/projects/${projectID}/releases`),
	getRelease: (id: string) => request<Release>("GET", `/releases/${id}`),
	listPerformance: (projectID: string, hours = 24) =>
		request<TxStat[]>(
			"GET",
			`/projects/${projectID}/performance?hours=${hours}`,
		),
	getTrace: (projectID: string, traceID: string) =>
		request<TraceData>(
			"GET",
			`/projects/${projectID}/traces/${encodeURIComponent(traceID)}`,
		),
	listProfiles: (
		projectID: string,
		opts?: { trace?: string; limit?: number },
	) => {
		const qs = new URLSearchParams();
		if (opts?.trace) qs.set("trace", opts.trace);
		if (opts?.limit) qs.set("limit", String(opts.limit));
		const q = qs.toString();
		return request<ProfileSummary[]>(
			"GET",
			`/projects/${projectID}/profiles${q ? `?${q}` : ""}`,
		);
	},
	getProfile: (projectID: string, profileID: string, thread?: string) =>
		request<ProfileDetail>(
			"GET",
			`/projects/${projectID}/profiles/${encodeURIComponent(profileID)}${
				thread ? `?thread=${encodeURIComponent(thread)}` : ""
			}`,
		),
	listProfileTransactions: (projectID: string) =>
		request<ProfileTransaction[]>(
			"GET",
			`/projects/${projectID}/profiles/transactions`,
		),
	aggregateProfile: (projectID: string, transaction: string) =>
		request<AggregateFlamegraph>(
			"GET",
			`/projects/${projectID}/profiles/aggregate?transaction=${encodeURIComponent(transaction)}`,
		),

	listMonitors: (projectID: string) =>
		request<Monitor[]>("GET", `/projects/${projectID}/monitors`),
	listMonitorsUptime: (projectID: string, days = 90) =>
		request<Record<string, MonitorUptime>>(
			"GET",
			`/projects/${projectID}/monitors/uptime?days=${days}`,
		),
	getMonitor: (projectID: string, monitorID: string) =>
		request<Monitor>("GET", `/projects/${projectID}/monitors/${monitorID}`),
	createMonitor: (
		projectID: string,
		b: {
			type?: string;
			name?: string;
			url?: string;
			method?: string;
			interval_seconds?: number;
			timeout_ms?: number;
			expected_status?: number;
			headers?: Record<string, string>;
			auth_type?: string;
			auth_username?: string;
			auth_secret?: string;
		},
	) => request<Monitor>("POST", `/projects/${projectID}/monitors`, b),
	testMonitor: (
		projectID: string,
		b: {
			url: string;
			method?: string;
			timeout_ms?: number;
			expected_status?: number;
			headers?: Record<string, string>;
			auth_type?: string;
			auth_username?: string;
			auth_secret?: string;
		},
	) => request<UptimeResult>("POST", `/projects/${projectID}/monitors/test`, b),
	updateMonitor: (
		projectID: string,
		monitorID: string,
		b: Record<string, unknown>,
	) =>
		request<Monitor>(
			"PATCH",
			`/projects/${projectID}/monitors/${monitorID}`,
			b,
		),
	deleteMonitor: (projectID: string, monitorID: string) =>
		request<void>("DELETE", `/projects/${projectID}/monitors/${monitorID}`),
	listCheckIns: (projectID: string, monitorID: string, limit = 50) =>
		request<CheckIn[]>(
			"GET",
			`/projects/${projectID}/monitors/${monitorID}/check-ins?limit=${limit}`,
		),
	listUptimeResults: (projectID: string, monitorID: string, limit = 100) =>
		request<UptimeResult[]>(
			"GET",
			`/projects/${projectID}/monitors/${monitorID}/uptime-results?limit=${limit}`,
		),

	getIssue: (id: string) => request<Issue>("GET", `/issues/${id}`),
	latestEvent: (issueID: string) =>
		request<EventDetail>("GET", `/issues/${issueID}/events/latest`),
	getEvent: (issueID: string, eventID: string) =>
		request<EventDetail>("GET", `/issues/${issueID}/events/${eventID}`),
	issueTags: (issueID: string, top?: number) =>
		request<IssueTagKey[]>(
			"GET",
			`/issues/${issueID}/tags${top ? `?top=${top}` : ""}`,
		),
	issueSeries: (issueID: string, opts?: { since?: number; until?: number }) => {
		const q = new URLSearchParams();
		if (opts?.since) q.set("since", String(Math.round(opts.since)));
		if (opts?.until) q.set("until", String(Math.round(opts.until)));
		const qs = q.toString();
		return request<IssueSeries>(
			"GET",
			`/issues/${issueID}/series${qs ? `?${qs}` : ""}`,
		);
	},
	issueActivity: (id: string) =>
		request<TurningPoint[]>("GET", `/issues/${id}/activity`),
	issueStats: (id: string, hours = 24) =>
		request<Bucket[]>("GET", `/issues/${id}/stats?hours=${hours}`),
	issueComments: (id: string) =>
		request<Comment[]>("GET", `/issues/${id}/comments`),
	addComment: (id: string, body: string) =>
		request<Comment>("POST", `/issues/${id}/comments`, { body }),
	tagValues: (projectID: string, key: string, q = "") =>
		request<string[]>(
			"GET",
			`/projects/${projectID}/tags/${encodeURIComponent(key)}/values${
				q ? `?q=${encodeURIComponent(q)}` : ""
			}`,
		),
	tagKeys: (projectID: string, q = "") =>
		request<string[]>(
			"GET",
			`/projects/${projectID}/tags${q ? `?q=${encodeURIComponent(q)}` : ""}`,
		),
	issuePeople: (id: string) =>
		request<IssuePeople>("GET", `/issues/${id}/participants`),
	markIssueSeen: (id: string) =>
		request<{ ok: boolean }>("POST", `/issues/${id}/seen`, {}),
	setIssueSubscription: (id: string, subscribed: boolean) =>
		request<{ subscribed: boolean }>("POST", `/issues/${id}/subscription`, {
			subscribed,
		}),
	assignIssue: (id: string, userID: string | null) =>
		request<Issue>("POST", `/issues/${id}/assign`, { user_id: userID }),
	setPriority: (id: string, priority: "high" | "medium" | "low") =>
		request<Issue>("POST", `/issues/${id}/priority`, { priority }),
	similarIssues: (id: string) =>
		request<Issue[]>("GET", `/issues/${id}/similar`),
	eventAttachments: (projectId: string, eventId: string) =>
		request<EventAttachment[]>(
			"GET",
			`/projects/${projectId}/events/${eventId}/attachments`,
		),
	suspectCommits: (issueId: string) =>
		request<SuspectCommit[]>("GET", `/issues/${issueId}/suspect-commits`),
	suspectFlags: (issueId: string) =>
		request<SuspectFlag[]>("GET", `/issues/${issueId}/suspect-flags`),
	issueFeedback: (issueId: string) =>
		request<Feedback[]>("GET", `/issues/${issueId}/feedback`),
	projectFeedback: (projectId: string) =>
		request<Feedback[]>("GET", `/projects/${projectId}/feedback`),
	mergeIssues: (targetId: string, sourceIds: string[]) =>
		request<Issue>("POST", `/issues/${targetId}/merge`, {
			source_ids: sourceIds,
		}),
	batchIssueStats: (projectID: string, ids: string[], hours = 24) =>
		request<Record<string, Bucket[]>>(
			"GET",
			`/projects/${projectID}/issue-stats?ids=${ids.join(",")}&hours=${hours}`,
		),
	resolveIssue: (id: string, opts: { in_next_release?: boolean } = {}) =>
		request<Issue>("POST", `/issues/${id}/resolve`, opts),
	muteIssue: (id: string, until?: string) =>
		request<Issue>("POST", `/issues/${id}/mute`, { until }),
	archiveIssue: (id: string, opts: ArchiveOpts = {}) =>
		request<Issue>("POST", `/issues/${id}/archive`, opts),
	unmuteIssue: (id: string) =>
		request<Issue>("POST", `/issues/${id}/unmute`, {}),
	reviewIssue: (id: string) =>
		request<Issue>("POST", `/issues/${id}/review`, {}),
};
