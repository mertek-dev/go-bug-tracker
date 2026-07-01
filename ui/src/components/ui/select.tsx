import type { SelectHTMLAttributes } from "react";
import { cn } from "#/lib/cn";

export function Select({
	className,
	...props
}: SelectHTMLAttributes<HTMLSelectElement>) {
	return (
		<select
			className={cn(
				"h-9 w-full cursor-pointer rounded-md border border-border bg-card px-2 text-foreground text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60",
				className,
			)}
			{...props}
		/>
	);
}
