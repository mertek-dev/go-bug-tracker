import { Switch as SwitchPrimitive } from "radix-ui";
import type { ComponentProps } from "react";
import { cn } from "#/lib/cn";

// shadcn/ui-style switch on Radix, themed with the app's tokens. Track is the
// accent color when on, elevated/gray when off; the thumb is white (bg).
export function Switch({
	className,
	...props
}: ComponentProps<typeof SwitchPrimitive.Root>) {
	return (
		<SwitchPrimitive.Root
			className={cn(
				"peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border border-transparent transition-colors",
				"focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60",
				"disabled:cursor-not-allowed disabled:opacity-50",
				"data-[state=checked]:bg-accent data-[state=unchecked]:bg-elevated",
				className,
			)}
			{...props}
		>
			<SwitchPrimitive.Thumb
				className={cn(
					"pointer-events-none block size-4 rounded-full bg-surface shadow-sm ring-0 transition-transform",
					"data-[state=checked]:translate-x-4 data-[state=unchecked]:translate-x-0.5",
				)}
			/>
		</SwitchPrimitive.Root>
	);
}
