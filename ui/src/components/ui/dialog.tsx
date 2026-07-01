import * as DialogPrimitive from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";
import { cn } from "#/lib/cn";

// shadcn/ui-style modal dialog on Radix, themed with the app's tokens.
export const Dialog = DialogPrimitive.Root;
export const DialogTrigger = DialogPrimitive.Trigger;
export const DialogClose = DialogPrimitive.Close;

export function DialogContent({
	className,
	children,
	...props
}: ComponentProps<typeof DialogPrimitive.Content>) {
	return (
		<DialogPrimitive.Portal>
			<DialogPrimitive.Overlay className="fixed inset-0 z-50 bg-black/50 data-[state=open]:animate-[fade-in_120ms_ease-out]" />
			<DialogPrimitive.Content
				className={cn(
					"-translate-x-1/2 -translate-y-1/2 fixed top-1/2 left-1/2 z-50 w-full max-w-lg",
					"rounded-lg border border-border bg-card p-5 shadow-lg outline-none",
					"data-[state=open]:animate-[fade-in_140ms_ease-out]",
					className,
				)}
				{...props}
			>
				{children}
				<DialogPrimitive.Close
					className="absolute top-3.5 right-3.5 cursor-pointer rounded-sm text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50"
					aria-label="Close"
				>
					<X className="size-4" />
				</DialogPrimitive.Close>
			</DialogPrimitive.Content>
		</DialogPrimitive.Portal>
	);
}

export function DialogHeader({
	title,
	description,
}: {
	title: ReactNode;
	description?: ReactNode;
}) {
	return (
		<div className="mb-4">
			<DialogPrimitive.Title className="font-semibold text-base text-foreground">
				{title}
			</DialogPrimitive.Title>
			{description ? (
				<DialogPrimitive.Description className="mt-1 text-muted-foreground text-sm">
					{description}
				</DialogPrimitive.Description>
			) : null}
		</div>
	);
}

export function DialogFooter({ className, ...props }: ComponentProps<"div">) {
	return (
		<div
			className={cn("mt-5 flex items-center justify-end gap-2", className)}
			{...props}
		/>
	);
}
