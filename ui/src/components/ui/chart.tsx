import type { ReactElement, ReactNode } from "react";
import { ResponsiveContainer, Tooltip } from "recharts";
import { cn } from "#/lib/cn";

// shadcn/ui-style charting on Recharts (the production charting library), themed
// with the app's CSS-variable tokens. ChartContainer is a responsive wrapper;
// ChartTooltip(+Content) is the shared themed hover tooltip.

export function ChartContainer({
	children,
	className,
	height,
}: {
	children: ReactElement;
	className?: string;
	height?: number | string;
}) {
	return (
		<div className={cn("w-full", className)} style={{ height }}>
			<ResponsiveContainer width="100%" height="100%">
				{children}
			</ResponsiveContainer>
		</div>
	);
}

// Recharts Tooltip, re-exported so chart code imports a single module.
export const ChartTooltip = Tooltip;

interface ChartTooltipContentProps {
	active?: boolean;
	label?: string | number;
	payload?: Array<{
		value?: number | string;
		name?: string;
		color?: string;
		fill?: string;
		payload?: Record<string, unknown>;
	}>;
	labelFormatter?: (label: string | number) => ReactNode;
	valueFormatter?: (
		value: number | string,
		entry: { name?: string; payload?: Record<string, unknown> },
	) => ReactNode;
	hideSwatch?: boolean;
}

export function ChartTooltipContent({
	active,
	label,
	payload,
	labelFormatter,
	valueFormatter,
	hideSwatch,
}: ChartTooltipContentProps) {
	if (!active || !payload?.length) return null;
	return (
		<div className="rounded-md border border-border bg-surface px-2 py-1 text-xs leading-tight shadow-lg">
			{label != null && label !== "" ? (
				<div className="mb-0.5 text-muted">
					{labelFormatter ? labelFormatter(label) : label}
				</div>
			) : null}
			{payload.map((p, i) => (
				<div
					// biome-ignore lint/suspicious/noArrayIndexKey: tooltip rows are positional
					key={i}
					className="flex items-center gap-1.5 font-medium text-fg"
				>
					{hideSwatch ? null : (
						<span
							className="size-2 shrink-0 rounded-[2px]"
							style={{ background: p.color || p.fill }}
						/>
					)}
					<span>
						{valueFormatter
							? valueFormatter(p.value ?? 0, {
									name: p.name,
									payload: p.payload,
								})
							: p.value}
					</span>
				</div>
			))}
		</div>
	);
}

// Shared cursor highlight for bar/area hover.
export const chartCursor = { fill: "var(--color-elevated)", opacity: 0.5 };
