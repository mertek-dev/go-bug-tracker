import { Card } from "#/components/ui/card";
import type { SentryEventData } from "#/lib/api";
import { m } from "#/translate/messages.js";

// Built-in highlight paths used when a project hasn't configured its own. A
// curated, Sentry-like set spanning release/environment, runtime contexts, the
// user, and the trace. Absent paths are simply skipped, so over-listing is safe.
export const DEFAULT_HIGHLIGHTS = [
	"release",
	"environment",
	"transaction",
	"contexts.browser.name",
	"contexts.os.name",
	"contexts.runtime.name",
	"contexts.device.model",
	"contexts.trace.trace_id",
	"user.email",
	"user.id",
	"user.ip_address",
	"user.geo.country_name",
];

// Highlights renders a curated grid of key event fields at the top of the detail.
// Which fields appear is configurable per project (Settings → Highlights); the
// values are resolved live from the event payload.
export function Highlights({
	data,
	paths,
}: {
	data?: SentryEventData;
	paths?: string[];
}) {
	const list = paths && paths.length > 0 ? paths : DEFAULT_HIGHLIGHTS;
	const resolved = list
		.map((p) => ({ path: p, value: getPath(data, p) }))
		.filter((r) => r.value !== "");
	if (resolved.length === 0) return null;

	return (
		<section className="mt-6">
			<h2 className="mb-2 font-medium text-sm">{m.issue_highlights()}</h2>
			<Card className="grid grid-cols-2 gap-x-4 gap-y-2 p-3 sm:grid-cols-3 lg:grid-cols-4">
				{resolved.map((r) => (
					<div key={r.path} className="min-w-0">
						<div className="truncate text-muted-foreground text-xs">
							{label(r.path)}
						</div>
						<div
							className="truncate font-mono text-foreground text-sm"
							title={r.value}
						>
							{r.value}
						</div>
					</div>
				))}
			</Card>
		</section>
	);
}

// getPath reads a dotted path from the event data, returning a display string
// ("" when missing or not a scalar). Arrays/objects are skipped (highlights are
// for scalar fields).
function getPath(data: unknown, path: string): string {
	let cur: unknown = data;
	for (const seg of path.split(".")) {
		if (cur == null || typeof cur !== "object") return "";
		cur = (cur as Record<string, unknown>)[seg];
	}
	if (cur == null) return "";
	if (typeof cur === "object") return "";
	return String(cur);
}

// label humanizes a highlight path for display: drops a leading "contexts.",
// keeps the last two segments, and title-cases them ("contexts.browser.name" →
// "Browser name").
function label(path: string): string {
	const segs = path.replace(/^contexts\./, "").split(".");
	const tail = segs.slice(-2).join(" ");
	return tail.replace(/_/g, " ").replace(/^\w/, (c) => c.toUpperCase());
}
