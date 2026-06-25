import { describe, expect, it } from "vitest";
import type { FlameNode } from "#/lib/api";
import { findPath, frameColor, layoutFlamegraph } from "./flamegraph";

// A small tree: root(10) → [a(6) → [c(4)], b(4)]
function tree(): FlameNode {
	const c: FlameNode = { name: "c", in_app: true, value: 4, self: 4 };
	const a: FlameNode = {
		name: "a",
		in_app: true,
		value: 6,
		self: 2,
		children: [c],
	};
	const b: FlameNode = { name: "b", in_app: false, value: 4, self: 4 };
	return { name: "all", in_app: true, value: 10, self: 0, children: [a, b] };
}

describe("layoutFlamegraph", () => {
	it("lays children out left-to-right with widths proportional to weight", () => {
		const root = tree();
		const boxes = layoutFlamegraph([root]);
		// root + a + c + b = 4 boxes
		expect(boxes).toHaveLength(4);

		const rootBox = boxes.find((x) => x.node.name === "all");
		expect(rootBox).toMatchObject({ depth: 0, x0: 0, x1: 1 });

		const a = boxes.find((x) => x.node.name === "a");
		const b = boxes.find((x) => x.node.name === "b");
		// a is 6/10 wide starting at 0; b is 4/10 wide starting at 0.6.
		expect(a).toMatchObject({ depth: 1, x0: 0 });
		expect(a?.x1).toBeCloseTo(0.6);
		expect(b?.x0).toBeCloseTo(0.6);
		expect(b?.x1).toBeCloseTo(1);

		// c sits under a at depth 2, width 4/10.
		const c = boxes.find((x) => x.node.name === "c");
		expect(c).toMatchObject({ depth: 2, x0: 0 });
		expect(c?.x1).toBeCloseTo(0.4);
	});

	it("zooms: focusing a subtree scales it to full width with ancestors above", () => {
		const root = tree();
		const a = root.children?.[0] as FlameNode;
		const path = findPath(root, a);
		expect(path?.map((n) => n.name)).toEqual(["all", "a"]);

		const boxes = layoutFlamegraph(path ?? []);
		// root (ancestor, full width) + a (focus, full width) + c (scaled to a)
		const rootBox = boxes.find((x) => x.node.name === "all");
		const aBox = boxes.find((x) => x.node.name === "a");
		const cBox = boxes.find((x) => x.node.name === "c");
		expect(rootBox?.ancestor).toBe(true);
		expect(aBox).toMatchObject({ ancestor: false, x0: 0, x1: 1 });
		// c is 4/6 of the focused width now (not 4/10).
		expect(cBox?.x1).toBeCloseTo(4 / 6);
		// b is not in the focused subtree.
		expect(boxes.find((x) => x.node.name === "b")).toBeUndefined();
	});
});

describe("findPath", () => {
	it("returns null for a node not in the tree", () => {
		const root = tree();
		const stray: FlameNode = { name: "x", in_app: true, value: 1, self: 1 };
		expect(findPath(root, stray)).toBeNull();
	});
});

describe("frameColor", () => {
	it("is stable for the same name and dims system frames", () => {
		expect(frameColor("foo", true)).toEqual(frameColor("foo", true));
		const app = frameColor("foo", true);
		const sys = frameColor("foo", false);
		// Same hue, lower saturation/lightness for system frames.
		expect(app.bg).not.toEqual(sys.bg);
	});
});
