import type { LabelHTMLAttributes } from "react";
import { cn } from "#/lib/cn";

export function Label({
	className,
	...props
}: LabelHTMLAttributes<HTMLLabelElement>) {
	return (
		<label
			className={cn("block font-medium text-foreground text-sm", className)}
			{...props}
		/>
	);
}
