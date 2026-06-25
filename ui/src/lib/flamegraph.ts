import type { FlameNode } from "#/lib/api";

// One laid-out frame box. x0/x1 are fractions in [0,1] of the focused width;
// depth is the row (0 = root).
export interface FlameBox {
	node: FlameNode;
	depth: number;
	x0: number;
	x1: number;
	ancestor: boolean; // part of the root→focus chain (rendered full-width)
}

// findPath returns the chain of nodes from root to target (inclusive), or null.
export function findPath(
	root: FlameNode,
	target: FlameNode,
): FlameNode[] | null {
	if (root === target) return [root];
	for (const child of root.children ?? []) {
		const sub = findPath(child, target);
		if (sub) return [root, ...sub];
	}
	return null;
}

// layoutFlamegraph places the root→focus ancestors full-width, then the focus
// subtree scaled so the focus node spans the full width. Children are laid out
// left-to-right in the order given (the server sorts them heaviest-first).
export function layoutFlamegraph(ancestors: FlameNode[]): FlameBox[] {
	const out: FlameBox[] = [];
	const focus = ancestors[ancestors.length - 1];
	ancestors.forEach((node, depth) => {
		out.push({
			node,
			depth,
			x0: 0,
			x1: 1,
			ancestor: depth < ancestors.length - 1,
		});
	});
	const scale = focus.value > 0 ? 1 / focus.value : 0;
	const place = (node: FlameNode, depth: number, x0: number) => {
		let cx = x0;
		for (const child of node.children ?? []) {
			const w = child.value * scale;
			out.push({
				node: child,
				depth: depth + 1,
				x0: cx,
				x1: cx + w,
				ancestor: false,
			});
			place(child, depth + 1, cx);
			cx += w;
		}
	};
	place(focus, ancestors.length - 1, 0);
	return out;
}

// frameColor maps a frame name to a stable color. In-app frames are vivid;
// system frames are dimmed. Text color flips with background lightness.
export function frameColor(
	name: string,
	inApp: boolean,
): { bg: string; fg: string } {
	let h = 0;
	for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0;
	const hue = h % 360;
	const sat = inApp ? 62 : 22;
	const light = inApp ? 58 : 40;
	return {
		bg: `hsl(${hue} ${sat}% ${light}%)`,
		fg: light > 52 ? "#16181d" : "#e6e8ee",
	};
}
