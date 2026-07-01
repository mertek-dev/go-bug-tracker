import type { InputHTMLAttributes } from "react";
import { cn } from "#/lib/cn";

export function Input({
	className,
	...props
}: InputHTMLAttributes<HTMLInputElement>) {
	return (
		<input
			className={cn(
				"h-9 w-full rounded-md border border-border bg-surface px-3 text-sm text-fg placeholder:text-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60",
				className,
			)}
			{...props}
		/>
	);
}
