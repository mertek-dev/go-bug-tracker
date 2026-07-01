import { Link } from "@tanstack/react-router";
import { useEffect, useMemo, useState } from "react";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { Tooltip } from "#/components/ui/tooltip";
import { api, type TraceData, type TraceSpan } from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatDuration } from "#/lib/format";
import { m } from "#/translate/messages.js";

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
	if (span.is_transaction) return "bg-primary";
	const op = span.op ?? "";
	if (op.startsWith("db")) return "bg-warning";
	if (op.startsWith("http")) return "bg-info";
	if (op.startsWith("cache") || op.startsWith("redis")) return "bg-success";
	return "bg-muted-foreground";
}

function extent(spans: TraceSpan[]): { start: number; total: number } {
	if (spans.length === 0) return { start: 0, total: 1 };
	const start = Math.min(...spans.map((x) => x.start_ms));
	const end = Math.max(...spans.map((x) => x.end_ms));
	return { start, total: Math.max(1, end - start) };
}

// SpanWaterfall renders the span tree as a timeline waterfall, given the spans.
export function SpanWaterfall({ spans }: { spans: TraceSpan[] }) {
	const { rows, start, total } = useMemo(() => {
		return { rows: orderSpans(spans), ...extent(spans) };
	}, [spans]);
	if (rows.length === 0) return null;
	return (
		<Card className="divide-y divide-border p-0">
			{rows.map(({ span, depth }) => {
				const leftPct = ((span.start_ms - start) / total) * 100;
				const widthPct = Math.max(0.5, (span.duration_ms / total) * 100);
				return (
					<div
						key={span.span_id}
						className="flex items-center gap-3 px-3 py-1.5 text-xs hover:bg-accent/30"
					>
						<div
							className="flex min-w-0 items-center gap-1.5"
							style={{ width: 280, paddingLeft: depth * 14 }}
						>
							<span
								className={cn("size-2 shrink-0 rounded-[2px]", opColor(span))}
							/>
							<span className="shrink-0 font-medium text-muted-foreground">
								{span.op || (span.is_transaction ? "transaction" : "span")}
							</span>
							<span className="truncate text-foreground">
								{span.is_transaction ? span.transaction : span.description}
							</span>
						</div>
						<div className="relative h-4 min-w-0 flex-1">
							<Tooltip
								content={`${span.op ?? ""} · ${formatDuration(span.duration_ms)}`}
							>
								<div
									className={cn(
										"absolute top-0.5 h-3 rounded-[2px]",
										opColor(span),
									)}
									style={{ left: `${leftPct}%`, width: `${widthPct}%` }}
								/>
							</Tooltip>
						</div>
						<span className="tabular w-16 shrink-0 text-right text-muted-foreground">
							{formatDuration(span.duration_ms)}
						</span>
					</div>
				);
			})}
		</Card>
	);
}

// TraceWaterfall self-fetches a trace and renders it inline (summary + waterfall
// + a link to the full trace page). Renders nothing if the trace has no spans
// (e.g. evicted by retention) so it can be dropped into a detail page safely.
export function TraceWaterfall({
	projectId,
	traceId,
}: {
	projectId: string;
	traceId: string;
}) {
	const [trace, setTrace] = useState<TraceData | null>(null);
	const [failed, setFailed] = useState(false);

	useEffect(() => {
		let active = true;
		setFailed(false);
		api
			.getTrace(projectId, traceId)
			.then((t) => active && setTrace(t))
			.catch(() => active && setFailed(true));
		return () => {
			active = false;
		};
	}, [projectId, traceId]);

	if (failed) return null;
	if (!trace)
		return (
			<section className="mt-6">
				<h2 className="mb-2 font-medium text-sm">{m.trace_title()}</h2>
				<div className="grid place-items-center py-6">
					<Spinner className="size-4" />
				</div>
			</section>
		);
	if (trace.spans.length === 0) return null;

	const { total } = extent(trace.spans);
	return (
		<section className="mt-6">
			<div className="mb-2 flex items-center justify-between gap-2">
				<h2 className="font-medium text-sm">{m.trace_title()}</h2>
				<Link
					to="/projects/$projectId/traces/$traceId"
					params={{ projectId, traceId }}
					className="cursor-pointer text-primary text-xs hover:underline"
				>
					{m.trace_view_full()}
				</Link>
			</div>
			<p className="mb-2 text-muted-foreground text-xs">
				{m.trace_summary({
					spans: trace.spans.length,
					duration: formatDuration(total),
				})}
			</p>
			<SpanWaterfall spans={trace.spans} />
		</section>
	);
}
