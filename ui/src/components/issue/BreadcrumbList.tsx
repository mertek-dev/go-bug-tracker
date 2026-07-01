import { useMemo, useState } from "react";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import type { SentryBreadcrumb } from "#/lib/api";
import { cn } from "#/lib/cn";
import { levelColor } from "#/lib/severity";
import { m } from "#/translate/messages.js";

// Breadcrumb levels in severity order, for the level filter dropdown.
const LEVELS = ["fatal", "error", "warning", "info", "debug"];

// BreadcrumbList renders an event's breadcrumb trail with a free-text search and
// level/type filters, plus structured rendering for the common breadcrumb shapes
// (http/fetch requests, navigations, queries) so they read at a glance.
export function BreadcrumbList({
	breadcrumbs,
}: {
	breadcrumbs: SentryBreadcrumb[];
}) {
	const [q, setQ] = useState("");
	const [level, setLevel] = useState("");
	const [type, setType] = useState("");

	// Distinct category/type values present, for the type filter.
	const types = useMemo(() => {
		const set = new Set<string>();
		for (const b of breadcrumbs) {
			const t = b.category || b.type;
			if (t) set.add(t);
		}
		return [...set].sort();
	}, [breadcrumbs]);

	const filtered = useMemo(() => {
		const needle = q.trim().toLowerCase();
		return breadcrumbs.filter((b) => {
			if (level && (b.level || "info") !== level) return false;
			if (type && (b.category || b.type) !== type) return false;
			if (needle && !searchText(b).toLowerCase().includes(needle)) return false;
			return true;
		});
	}, [breadcrumbs, q, level, type]);

	return (
		<section className="mt-6">
			<div className="mb-2 flex flex-wrap items-center justify-between gap-2">
				<h2 className="font-medium text-sm">{m.issue_breadcrumbs()}</h2>
				<div className="flex items-center gap-2">
					<Input
						value={q}
						onChange={(e) => setQ(e.target.value)}
						placeholder={m.breadcrumb_search()}
						className="h-8 w-40"
					/>
					<Select
						value={level}
						onChange={(e) => setLevel(e.target.value)}
						className="h-8 w-28"
						aria-label={m.breadcrumb_level()}
					>
						<option value="">{m.breadcrumb_all_levels()}</option>
						{LEVELS.map((l) => (
							<option key={l} value={l}>
								{l}
							</option>
						))}
					</Select>
					{types.length > 1 ? (
						<Select
							value={type}
							onChange={(e) => setType(e.target.value)}
							className="h-8 w-32"
							aria-label={m.breadcrumb_type()}
						>
							<option value="">{m.breadcrumb_all_types()}</option>
							{types.map((t) => (
								<option key={t} value={t}>
									{t}
								</option>
							))}
						</Select>
					) : null}
				</div>
			</div>
			{filtered.length === 0 ? (
				<p className="text-muted-foreground text-xs">
					{m.breadcrumb_none_match()}
				</p>
			) : (
				<ul className="overflow-hidden rounded-md border border-border">
					{filtered.map((b, i) => (
						<li
							// Breadcrumbs have no stable id; index within the filtered trail is
							// the only positional key available.
							// biome-ignore lint/suspicious/noArrayIndexKey: no stable breadcrumb id
							key={i}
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
							<span className="w-24 shrink-0 truncate text-muted-foreground">
								{b.category || b.type || "—"}
							</span>
							<span className="min-w-0 flex-1">
								<BreadcrumbBody crumb={b} />
							</span>
							<span className="shrink-0 text-muted-foreground tabular-nums">
								{formatTime(b.timestamp)}
							</span>
						</li>
					))}
				</ul>
			)}
		</section>
	);
}

// BreadcrumbBody renders the structured content of one breadcrumb: an http/fetch
// request as METHOD url [status], a navigation as from → to, otherwise the
// message or a compact key=value summary of its data.
function BreadcrumbBody({ crumb }: { crumb: SentryBreadcrumb }) {
	const d = crumb.data ?? {};
	const method = d.method ? String(d.method) : "";
	const url = d.url ? String(d.url) : "";
	const status = d.status_code ?? d.statusCode;

	if (method || url) {
		const code = status != null ? Number(status) : undefined;
		return (
			<span className="flex min-w-0 items-baseline gap-1.5 font-mono text-foreground">
				{method ? <span className="font-medium">{method}</span> : null}
				<span className="min-w-0 truncate">{url}</span>
				{code != null ? (
					<span
						className={cn(
							"shrink-0 font-medium",
							code >= 500
								? "text-error"
								: code >= 400
									? "text-warning"
									: "text-success",
						)}
					>
						{code}
					</span>
				) : null}
			</span>
		);
	}

	if (d.from !== undefined || d.to !== undefined) {
		return (
			<span className="truncate font-mono text-foreground">
				{String(d.from ?? "?")} → {String(d.to ?? "?")}
			</span>
		);
	}

	if (crumb.message) {
		return (
			<span className="break-words font-mono text-foreground">
				{crumb.message}
			</span>
		);
	}

	const summary = compactData(d);
	return (
		<span className="truncate font-mono text-muted-foreground">
			{summary || "—"}
		</span>
	);
}

// searchText flattens a breadcrumb into one string for free-text matching.
function searchText(b: SentryBreadcrumb): string {
	const parts = [b.message, b.category, b.type, b.level];
	if (b.data) {
		for (const [k, v] of Object.entries(b.data)) {
			parts.push(k, String(v));
		}
	}
	return parts.filter(Boolean).join(" ");
}

function compactData(d: Record<string, unknown>): string {
	return Object.keys(d)
		.slice(0, 4)
		.map((k) => `${k}=${String(d[k])}`)
		.join("  ");
}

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

// formatTime renders a breadcrumb timestamp (epoch seconds or RFC3339) as a
// local HH:MM:SS, or "" when absent/unparseable.
function formatTime(ts?: number | string): string {
	if (ts == null) return "";
	const ms = typeof ts === "number" ? ts * 1000 : Date.parse(ts);
	if (Number.isNaN(ms)) return "";
	return new Date(ms).toLocaleTimeString();
}
