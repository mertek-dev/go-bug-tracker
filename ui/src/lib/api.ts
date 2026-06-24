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

async function request<T>(
	method: Method,
	path: string,
	body?: unknown,
): Promise<T> {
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

	if (res.status === 204) return undefined as T;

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
	return (json as { data?: T } | null)?.data as T;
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
};
