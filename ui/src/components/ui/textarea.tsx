import type { Ref, TextareaHTMLAttributes } from "react";
import { cn } from "#/lib/cn";

export function Textarea({
	className,
	ref,
	...props
}: TextareaHTMLAttributes<HTMLTextAreaElement> & {
	ref?: Ref<HTMLTextAreaElement>;
}) {
	return (
		<textarea
			ref={ref}
			className={cn(
				"w-full rounded-md border border-border bg-card px-3 py-2 text-foreground text-sm placeholder:text-muted-foreground/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/60",
				className,
			)}
			{...props}
		/>
	);
}
