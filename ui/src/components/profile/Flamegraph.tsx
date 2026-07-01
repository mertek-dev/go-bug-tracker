import { useMemo, useState } from "react";
import type { FlameNode } from "#/lib/api";
import {
	type FlameBox,
	findPath,
	frameColor,
	layoutFlamegraph,
} from "#/lib/flamegraph";
import { m } from "#/translate/messages.js";

const ROW = 20; // px per flamegraph row

/**
 * Flamegraph renders a server-aggregated icicle tree: the root sits on top and
 * children fan out below, each bar's width proportional to its sample weight.
 * Click a frame to zoom into its subtree; the ancestor chain stays as full-width
 * bars above (click one, or "Reset zoom", to zoom back out). Aggregation lives
 * on the server — this only lays out and paints the tree it's handed.
 */
export function Flamegraph({ root }: { root: FlameNode }) {
	const [focus, setFocus] = useState<FlameNode>(root);
	const [hover, setHover] = useState<{
		box: FlameBox;
		x: number;
		y: number;
	} | null>(null);

	// Ancestor chain root→focus (so zoom can walk back up).
	const ancestors = useMemo(
		() => findPath(root, focus) ?? [root],
		[root, focus],
	);

	const boxes = useMemo(() => layoutFlamegraph(ancestors), [ancestors]);

	const total = root.value || 1;
	const maxDepth = boxes.reduce((mx, b) => Math.max(mx, b.depth), 0);

	return (
		<div className="relative">
			{focus !== root ? (
				<button
					type="button"
					onClick={() => setFocus(root)}
					className="mb-2 cursor-pointer rounded-sm border border-border px-2 py-0.5 text-muted-foreground text-xs hover:bg-accent"
				>
					{m.flame_reset_zoom()}
				</button>
			) : null}

			<div
				className="relative w-full overflow-hidden rounded-md border border-border bg-accent/20 text-[11px]"
				style={{ height: (maxDepth + 1) * ROW }}
				role="img"
				aria-label={`flamegraph, ${total} samples`}
				onMouseLeave={() => setHover(null)}
			>
				{boxes.map((b) => {
					const widthPct = (b.x1 - b.x0) * 100;
					const color = frameColor(b.node.name, b.node.in_app);
					return (
						<button
							type="button"
							key={`${b.depth}:${b.x0}:${b.node.name}`}
							onClick={() => setFocus(b.node)}
							onMouseMove={(e) =>
								setHover({ box: b, x: e.clientX, y: e.clientY })
							}
							className="absolute box-border cursor-pointer overflow-hidden whitespace-nowrap border-[0.5px] border-bg/40 px-1 text-left leading-[19px] hover:brightness-110"
							style={{
								left: `${b.x0 * 100}%`,
								width: `${widthPct}%`,
								top: b.depth * ROW,
								height: ROW,
								background: color.bg,
								color: color.fg,
								opacity: b.ancestor ? 0.55 : 1,
							}}
						>
							{widthPct > 6 ? b.node.name : ""}
						</button>
					);
				})}
			</div>

			{hover ? <Tooltip hover={hover} total={total} /> : null}
		</div>
	);
}

function Tooltip({
	hover,
	total,
}: {
	hover: { box: FlameBox; x: number; y: number };
	total: number;
}) {
	const n = hover.box.node;
	const pct = ((n.value / total) * 100).toFixed(1);
	const selfPct = ((n.self / total) * 100).toFixed(1);
	return (
		<div
			className="pointer-events-none fixed z-50 max-w-xs rounded-md border border-border bg-card px-2.5 py-1.5 text-xs shadow-lg"
			style={{ left: hover.x + 12, top: hover.y + 12 }}
		>
			<div className="break-all font-medium font-mono">{n.name}</div>
			{n.file ? (
				<div className="break-all text-muted-foreground">
					{n.file}
					{n.line ? `:${n.line}` : ""}
				</div>
			) : null}
			<div className="mt-1 text-muted-foreground">
				{m.flame_tooltip_total()}: {pct}% · {m.flame_tooltip_self()}: {selfPct}%
			</div>
			<div className="text-muted-foreground">
				{m.flame_tooltip_samples({ count: n.value })}
			</div>
		</div>
	);
}
