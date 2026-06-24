import { clientEnv } from "#/env";

// Resource types (mirror docs/openapi.yaml).
export interface User {
	id: string;
	email: string;
	display_name: string;
	role: "admin" | "member";
}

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
	keys?: ProjectKey[];
	created_at: string;
}

export interface Issue {
	id: string;
	short_id: number;
	title: string;
	type: string;
	value: string;
	culprit: string;
	level: string;
	status: "unresolved" | "resolved" | "ignored";
	is_muted: boolean;
	times_seen: number;
	first_seen: string;
	last_seen: string;
	first_release?: string;
	last_release?: string;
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
}
export interface SentryEventData {
	platform?: string;
	transaction?: string;
	environment?: string;
	release?: string;
	exception?: { values?: SentryException[] };
	breadcrumbs?: { values?: SentryBreadcrumb[] };
	contexts?: Record<string, Record<string, unknown>>;
	tags?: Record<string, string>;
	[k: string]: unknown;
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

type Method = "GET" | "POST" | "PUT" | "DELETE";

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
	login: (b: { email: string; password: string }) =>
		request<User>("POST", "/auth/login", b),
	logout: () => request<void>("POST", "/auth/logout"),
	me: () => request<User>("GET", "/auth/me"),

	listTeams: () => request<Team[]>("GET", "/teams/"),
	createTeam: (b: { name: string; slug?: string }) =>
		request<Team>("POST", "/teams/", b),

	listProjects: () => request<Project[]>("GET", "/projects/"),
	createProject: (b: {
		name: string;
		platform?: string;
		slug?: string;
		team_id?: string;
	}) => request<Project>("POST", "/projects/", b),
	getProject: (id: string) => request<Project>("GET", `/projects/${id}`),

	listIssues: (
		projectID: string,
		params?: { status?: string; query?: string; cursor?: string },
	) => {
		const q = new URLSearchParams();
		if (params?.status) q.set("status", params.status);
		if (params?.query) q.set("query", params.query);
		if (params?.cursor) q.set("cursor", params.cursor);
		const qs = q.toString();
		return requestPage<Issue>(
			`/projects/${projectID}/issues${qs ? `?${qs}` : ""}`,
		);
	},
	getIssue: (id: string) => request<Issue>("GET", `/issues/${id}`),
	latestEvent: (issueID: string) =>
		request<EventDetail>("GET", `/issues/${issueID}/events/latest`),
	resolveIssue: (id: string) =>
		request<Issue>("POST", `/issues/${id}/resolve`, {}),
	muteIssue: (id: string, until?: string) =>
		request<Issue>("POST", `/issues/${id}/mute`, { until }),
	unmuteIssue: (id: string) =>
		request<Issue>("POST", `/issues/${id}/unmute`, {}),
};
