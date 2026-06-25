import { ChevronDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

export type Priority = "high" | "medium" | "low";

const ORDER: Priority[] = ["high", "medium", "low"];

const META: Record<
	Priority,
	{ bars: number; color: string; label: () => string }
> = {
	high: { bars: 3, color: "bg-error", label: () => m.priority_high() },
	medium: { bars: 2, color: "bg-warning", label: () => m.priority_medium() },
	low: { bars: 1, color: "bg-muted", label: () => m.priority_low() },
};

/** Three ascending bars; `bars` of them are lit in the priority color. */
export function PriorityBars({ priority }: { priority: Priority }) {
	const { bars, color } = META[priority];
	return (
		<span className="inline-flex items-end gap-px" aria-hidden>
			{[1, 2, 3].map((n) => (
				<span
					key={n}
					className={cn("w-0.5 rounded-[1px]", n <= bars ? color : "bg-border")}
					style={{ height: `${3 + n * 2}px` }}
				/>
			))}
		</span>
	);
}

/**
 * Settable priority control: a compact bars+label button that opens a menu of
 * high/medium/low. `onChange` is called with the chosen value.
 */
export function PriorityControl({
	priority,
	onChange,
	disabled,
	triggerLabel,
}: {
	priority: Priority;
	onChange: (p: Priority) => void;
	disabled?: boolean;
	/** When set, the trigger shows this label (e.g. bulk "Set priority") instead
	 *  of being icon-only. */
	triggerLabel?: string;
}) {
	const [open, setOpen] = useState(false);
	const ref = useRef<HTMLDivElement>(null);

	useEffect(() => {
		if (!open) return;
		function onDoc(e: MouseEvent) {
			if (ref.current && !ref.current.contains(e.target as Node))
				setOpen(false);
		}
		function onKey(e: KeyboardEvent) {
			if (e.key === "Escape") setOpen(false);
		}
		document.addEventListener("mousedown", onDoc);
		document.addEventListener("keydown", onKey);
		return () => {
			document.removeEventListener("mousedown", onDoc);
			document.removeEventListener("keydown", onKey);
		};
	}, [open]);

	return (
		<div ref={ref} className="relative">
			<button
				type="button"
				disabled={disabled}
				onClick={() => setOpen((v) => !v)}
				title={triggerLabel ?? META[priority].label()}
				aria-label={triggerLabel ?? META[priority].label()}
				className={cn(
					"inline-flex cursor-pointer items-center gap-1 rounded-md border border-border py-1 text-fg hover:border-accent/50 disabled:opacity-50",
					triggerLabel ? "px-2 text-xs" : "px-1.5",
				)}
				aria-haspopup="listbox"
				aria-expanded={open}
			>
				<PriorityBars priority={priority} />
				{triggerLabel ? <span>{triggerLabel}</span> : null}
				<ChevronDown className="size-3 text-muted" />
			</button>
			{open ? (
				<ul
					// biome-ignore lint/a11y/noNoninteractiveElementToInteractiveRole: lightweight listbox built on a ul
					role="listbox"
					className="absolute right-0 z-30 mt-1 w-32 overflow-hidden rounded-md border border-border bg-surface p-1 shadow-lg"
				>
					{ORDER.map((p) => (
						<li key={p}>
							<button
								type="button"
								role="option"
								aria-selected={p === priority}
								onClick={() => {
									setOpen(false);
									if (p !== priority) onChange(p);
								}}
								className={cn(
									"flex w-full cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-left text-sm hover:bg-elevated",
									p === priority ? "text-fg" : "text-muted",
								)}
							>
								<PriorityBars priority={p} />
								{META[p].label()}
							</button>
						</li>
					))}
				</ul>
			) : null}
		</div>
	);
}
