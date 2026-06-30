import * as ProgressPrimitive from "@radix-ui/react-progress";
import type { ComponentProps } from "react";
import { cn } from "#/lib/cn";

// shadcn/ui-style progress bar on Radix, themed with the app's tokens. Used for
// proportion bars (e.g. a tag value's share of an issue's events).
export function Progress({
	className,
	indicatorClassName,
	value = 0,
	...props
}: ComponentProps<typeof ProgressPrimitive.Root> & {
	value?: number;
	indicatorClassName?: string;
}) {
	return (
		<ProgressPrimitive.Root
			value={value}
			className={cn(
				"relative h-2 w-full overflow-hidden rounded-full bg-elevated",
				className,
			)}
			{...props}
		>
			<ProgressPrimitive.Indicator
				className={cn(
					"h-full rounded-full bg-accent transition-all",
					indicatorClassName,
				)}
				style={{
					transform: `translateX(-${100 - Math.min(100, Math.max(0, value))}%)`,
				}}
			/>
		</ProgressPrimitive.Root>
	);
}
