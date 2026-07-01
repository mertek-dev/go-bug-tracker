import type { ComponentProps } from "react";
import { Drawer as DrawerPrimitive } from "vaul";
import { cn } from "#/lib/cn";

// shadcn/ui-style Drawer on vaul, themed with the app's tokens. Supports any
// `direction` (default "bottom"); the issue sidebar uses "right". Positioning is
// driven by the data-vaul-drawer-direction attribute vaul sets on the content,
// so one Content style serves every direction.
export function Drawer(props: ComponentProps<typeof DrawerPrimitive.Root>) {
	return <DrawerPrimitive.Root {...props} />;
}

export const DrawerTrigger = DrawerPrimitive.Trigger;
export const DrawerClose = DrawerPrimitive.Close;
export const DrawerPortal = DrawerPrimitive.Portal;
export const DrawerTitle = DrawerPrimitive.Title;
export const DrawerDescription = DrawerPrimitive.Description;

export function DrawerOverlay({
	className,
	...props
}: ComponentProps<typeof DrawerPrimitive.Overlay>) {
	return (
		<DrawerPrimitive.Overlay
			className={cn("fixed inset-0 z-50 bg-black/50", className)}
			{...props}
		/>
	);
}

export function DrawerContent({
	className,
	children,
	...props
}: ComponentProps<typeof DrawerPrimitive.Content>) {
	return (
		<DrawerPortal>
			<DrawerOverlay />
			<DrawerPrimitive.Content
				className={cn(
					"group/drawer-content fixed z-50 flex flex-col bg-surface outline-none",
					// Bottom (default): full-width sheet rising from the bottom.
					"data-[vaul-drawer-direction=bottom]:inset-x-0 data-[vaul-drawer-direction=bottom]:bottom-0 data-[vaul-drawer-direction=bottom]:max-h-[85vh] data-[vaul-drawer-direction=bottom]:rounded-t-xl data-[vaul-drawer-direction=bottom]:border-border data-[vaul-drawer-direction=bottom]:border-t",
					// Right: full-height side panel.
					"data-[vaul-drawer-direction=right]:inset-y-0 data-[vaul-drawer-direction=right]:right-0 data-[vaul-drawer-direction=right]:w-[22rem] data-[vaul-drawer-direction=right]:max-w-[88vw] data-[vaul-drawer-direction=right]:border-border data-[vaul-drawer-direction=right]:border-l",
					// Left: full-height side panel.
					"data-[vaul-drawer-direction=left]:inset-y-0 data-[vaul-drawer-direction=left]:left-0 data-[vaul-drawer-direction=left]:w-[22rem] data-[vaul-drawer-direction=left]:max-w-[88vw] data-[vaul-drawer-direction=left]:border-border data-[vaul-drawer-direction=left]:border-r",
					className,
				)}
				{...props}
			>
				{/* Drag handle, shown only for the bottom sheet. */}
				<div className="mx-auto mt-3 hidden h-1.5 w-12 shrink-0 rounded-full bg-elevated group-data-[vaul-drawer-direction=bottom]/drawer-content:block" />
				{children}
			</DrawerPrimitive.Content>
		</DrawerPortal>
	);
}

export function DrawerHeader({ className, ...props }: ComponentProps<"div">) {
	return (
		<div
			className={cn(
				"flex items-center justify-between gap-2 border-border border-b px-4 py-3",
				className,
			)}
			{...props}
		/>
	);
}
