import {
	type ReactNode,
	type RefObject,
	useEffect,
	useLayoutEffect,
	useRef,
	useState,
} from "react";
import { createPortal } from "react-dom";

interface Pos {
	top: number;
	left?: number;
	right?: number;
}

/**
 * Popover renders a floating panel into a portal on document.body with fixed
 * positioning anchored to `anchorRef`. Portaling escapes ancestor stacking
 * contexts and `overflow` clipping — list rows give their cells `z-10`, which
 * would otherwise trap (and let later rows paint over) an in-flow dropdown.
 * Closes on Escape and on a pointer-down outside both the anchor and the panel.
 */
export function Popover({
	open,
	onClose,
	anchorRef,
	align = "right",
	className,
	children,
}: {
	open: boolean;
	onClose: () => void;
	anchorRef: RefObject<HTMLElement | null>;
	align?: "left" | "right";
	className?: string;
	children: ReactNode;
}) {
	const panelRef = useRef<HTMLDivElement>(null);
	const [pos, setPos] = useState<Pos | null>(null);

	useLayoutEffect(() => {
		if (!open) return;
		const update = () => {
			const a = anchorRef.current;
			if (!a) return;
			const r = a.getBoundingClientRect();
			const top = r.bottom + 4;
			setPos(
				align === "right"
					? { top, right: window.innerWidth - r.right }
					: { top, left: r.left },
			);
		};
		update();
		window.addEventListener("scroll", update, true);
		window.addEventListener("resize", update);
		return () => {
			window.removeEventListener("scroll", update, true);
			window.removeEventListener("resize", update);
		};
	}, [open, align, anchorRef]);

	useEffect(() => {
		if (!open) return;
		function onDown(e: MouseEvent) {
			const t = e.target as Node;
			if (anchorRef.current?.contains(t) || panelRef.current?.contains(t))
				return;
			onClose();
		}
		function onKey(e: KeyboardEvent) {
			if (e.key === "Escape") onClose();
		}
		document.addEventListener("mousedown", onDown);
		document.addEventListener("keydown", onKey);
		return () => {
			document.removeEventListener("mousedown", onDown);
			document.removeEventListener("keydown", onKey);
		};
	}, [open, onClose, anchorRef]);

	if (!open || !pos) return null;
	return createPortal(
		<div
			ref={panelRef}
			style={{
				position: "fixed",
				top: pos.top,
				left: pos.left,
				right: pos.right,
				zIndex: 50,
			}}
			className={className}
		>
			{children}
		</div>,
		document.body,
	);
}
