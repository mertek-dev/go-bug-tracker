import type { CodeMapping } from "#/lib/api";

// repoFrameUrl builds an "open in repo" link for a stack frame from a project's
// code mapping. Returns null when there's not enough config (no repo / filename).
// GitHub: {repo}/blob/{branch}/{path}#L{line}; GitLab: {repo}/-/blob/{branch}/{path}#L{line}.
export function repoFrameUrl(
	cm: CodeMapping | undefined,
	filename: string | undefined,
	lineno?: number,
): string | null {
	if (!cm?.repo_url || !filename) return null;
	const base = cm.repo_url.replace(/\/+$/, "");
	let path = filename;
	const prefix = cm.path_prefix?.trim();
	if (prefix && path.startsWith(prefix)) path = path.slice(prefix.length);
	path = path.replace(/^\/+/, "");
	if (!path) return null;
	const branch = cm.branch?.trim() || "main";
	const line = lineno ? `#L${lineno}` : "";
	const provider =
		cm.provider || (base.includes("gitlab") ? "gitlab" : "github");
	const blob = provider === "gitlab" ? "/-/blob/" : "/blob/";
	return `${base}${blob}${branch}/${path}${line}`;
}
