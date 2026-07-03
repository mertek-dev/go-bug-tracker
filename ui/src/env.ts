// Runtime + build-time environment access.
//
// In production the container entrypoint (cmd/run) writes `window.__ENV__` from
// VITE_* env vars at boot, so the same build can be reconfigured per deployment.
// In dev (Vite), `window.__ENV__` is absent and we fall back to import.meta.env.

type EnvRecord = Record<string, string | undefined>;

const runtimeEnv: EnvRecord =
	(typeof window !== "undefined" &&
		(window as unknown as { __ENV__?: EnvRecord }).__ENV__) ||
	{};

/** Read a VITE_* variable: runtime (window.__ENV__) first, then build-time. */
export function readEnv(key: string): string {
	return runtimeEnv[key] ?? (import.meta.env as EnvRecord)[key] ?? "";
}

/**
 * Typed client config. API base is empty by default: the SPA is served same-origin
 * as the API (prod) or proxied to it by Vite (dev), so relative `/api` URLs work.
 */
export const clientEnv = {
	apiBaseUrl: readEnv("VITE_API_BASE_URL"),
	// Product name shown in the browser tab. Configured at deploy time via
	// SITE_TITLE (→ window.__ENV__.VITE_SITE_TITLE, injected by cmd/run).
	siteTitle: readEnv("VITE_SITE_TITLE") || "Go Bug Tracker",
} as const;
