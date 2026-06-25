import { createFileRoute, Link } from "@tanstack/react-router";
import { useEffect, useMemo, useState } from "react";
import { Breadcrumbs } from "#/components/Breadcrumbs";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { Card } from "#/components/ui/card";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api, type TraceData, type TraceSpan } from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatDuration } from "#/lib/format";
import { useDocumentTitle } from "#/lib/useDocumentTitle";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute(
	"/_app/projects/$projectId/traces/$traceId",
)({
	component: TracePage,
});

type Row = { span: TraceSpan; depth: number };

// orderSpans builds the parent→child tree and returns a depth-tagged DFS order.
function orderSpans(spans: TraceSpan[]): Row[] {
	const byId = new Map(spans.map((s) => [s.span_id, s]));
	const children = new Map<string, TraceSpan[]>();
	const roots: TraceSpan[] = [];
	for (const s of spans) {
		const p = s.parent_span_id;
		if (p && byId.has(p)) {
			(children.get(p) ?? children.set(p, []).get(p))?.push(s);
		} else {
			roots.push(s);
		}
	}
	const byStart = (a: TraceSpan, b: TraceSpan) => a.start_ms - b.start_ms;
	const out: Row[] = [];
	const walk = (s: TraceSpan, depth: number) => {
		out.push({ span: s, depth });
		const ch = children.get(s.span_id);
		if (ch) for (const c of ch.sort(byStart)) walk(c, depth + 1);
	};
	for (const r of roots.sort(byStart)) walk(r, 0);
	return out;
}

function opColor(span: TraceSpan): string {
	if (span.is_transaction) return "bg-accent";
	const op = span.op ?? "";
	if (op.startsWith("db")) return "bg-warning";
	if (op.startsWith("http")) return "bg-info";
	if (op.startsWith("cache") || op.startsWith("redis")) return "bg-success";
	return "bg-muted";
}

function TracePage() {
	const { projectId, traceId } = Route.useParams();
	const project = useProject(projectId);
	useDocumentTitle(m.trace_title(), project?.name);
	const [trace, setTrace] = useState<TraceData | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		setError("");
		api
			.getTrace(projectId, traceId)
			.then((t) => active && setTrace(t))
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		return () => {
			active = false;
		};
	}, [projectId, traceId]);

	const { rows, start, total } = useMemo(() => {
		const spans = trace?.spans ?? [];
		if (spans.length === 0) return { rows: [], start: 0, total: 0 };
		const s = Math.min(...spans.map((x) => x.start_ms));
		const e = Math.max(...spans.map((x) => x.end_ms));
		return { rows: orderSpans(spans), start: s, total: Math.max(1, e - s) };
	}, [trace]);

	if (error)
		return <div className="p-3 sm:p-4 text-error text-sm">{error}</div>;
	if (!trace) return <FullscreenSpinner />;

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
					{
						label: m.perf_title(),
						to: "/projects/$projectId/performance",
						params: { projectId },
					},
					{ label: m.trace_title() },
				]}
			/>
			<p className="mt-1 font-mono text-muted text-xs">{trace.trace_id}</p>
			<p className="mt-1 text-muted text-sm">
				{m.trace_summary({
					spans: rows.length,
					duration: formatDuration(total),
				})}
			</p>

			{trace.errors.length > 0 ? (
				<section className="mt-5">
					<h2 className="mb-2 font-medium text-sm">{m.trace_errors_title()}</h2>
					<ul className="space-y-2">
						{trace.errors.map((e) => (
							<li key={e.event_id}>
								<Link
									to="/projects/$projectId/issues/$issueId"
									params={{ projectId, issueId: e.issue_id }}
									className="block cursor-pointer"
								>
									<Card className="flex items-center gap-3 px-4 py-2.5 transition-colors hover:border-accent/50">
										<SeverityDot level={e.level} />
										<span className="truncate font-medium font-mono text-sm">
											{e.type}
										</span>
										<span className="truncate text-muted text-xs">
											{e.value}
										</span>
									</Card>
								</Link>
							</li>
						))}
					</ul>
				</section>
			) : null}

			<h2 className="mt-5 mb-2 font-medium text-sm">
				{m.trace_waterfall_title()}
			</h2>
			<Card className="divide-y divide-border p-0">
				{rows.map(({ span, depth }) => {
					const leftPct = ((span.start_ms - start) / total) * 100;
					const widthPct = Math.max(0.5, (span.duration_ms / total) * 100);
					return (
						<div
							key={span.span_id}
							className="flex items-center gap-3 px-3 py-1.5 text-xs hover:bg-elevated/30"
						>
							<div
								className="flex min-w-0 items-center gap-1.5"
								style={{ width: 280, paddingLeft: depth * 14 }}
							>
								<span
									className={cn("size-2 shrink-0 rounded-[2px]", opColor(span))}
								/>
								<span className="shrink-0 font-medium text-muted">
									{span.op || (span.is_transaction ? "transaction" : "span")}
								</span>
								<span className="truncate text-fg">
									{span.is_transaction ? span.transaction : span.description}
								</span>
							</div>
							{/* timeline track */}
							<div className="relative h-4 min-w-0 flex-1">
								<div
									className={cn(
										"absolute top-0.5 h-3 rounded-[2px]",
										opColor(span),
									)}
									style={{ left: `${leftPct}%`, width: `${widthPct}%` }}
									title={`${span.op ?? ""} · ${formatDuration(span.duration_ms)}`}
								/>
							</div>
							<span className="tabular w-16 shrink-0 text-right text-muted">
								{formatDuration(span.duration_ms)}
							</span>
						</div>
					);
				})}
			</Card>
		</div>
	);
}
