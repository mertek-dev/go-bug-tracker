import * as TooltipPrimitive from "@radix-ui/react-tooltip";
import type { ComponentProps, ReactNode } from "react";
import { cn } from "#/lib/cn";

// shadcn/ui-style tooltip on Radix, themed with the app's tokens. Replaces the
// native `title=` attribute so hints render with the app's styling + a portal.
export const TooltipProvider = TooltipPrimitive.Provider;
export const TooltipRoot = TooltipPrimitive.Root;
export const TooltipTrigger = TooltipPrimitive.Trigger;

export function TooltipContent({
	className,
	sideOffset = 6,
	...props
}: ComponentProps<typeof TooltipPrimitive.Content>) {
	return (
		<TooltipPrimitive.Portal>
			<TooltipPrimitive.Content
				sideOffset={sideOffset}
				className={cn(
					"z-50 max-w-xs rounded-md border border-border bg-card px-2 py-1 text-foreground text-xs shadow-lg",
					className,
				)}
				{...props}
			>
				{props.children}
				<TooltipPrimitive.Arrow className="fill-border" />
			</TooltipPrimitive.Content>
		</TooltipPrimitive.Portal>
	);
}

// Tooltip is the common case: wrap a trigger, show `content` on hover/focus.
// `asChild` (default true) lets the existing element be the trigger without an
// extra wrapper node. Pass delayDuration to override the hover delay.
export function Tooltip({
	content,
	children,
	asChild = true,
	side,
	delayDuration = 200,
	className,
}: {
	content: ReactNode;
	children: ReactNode;
	asChild?: boolean;
	side?: "top" | "right" | "bottom" | "left";
	delayDuration?: number;
	className?: string;
}) {
	if (content == null || content === "") return <>{children}</>;
	return (
		<TooltipRoot delayDuration={delayDuration}>
			<TooltipTrigger asChild={asChild}>{children}</TooltipTrigger>
			<TooltipContent side={side} className={className}>
				{content}
			</TooltipContent>
		</TooltipRoot>
	);
}
