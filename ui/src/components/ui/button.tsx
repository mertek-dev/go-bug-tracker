import { cva, type VariantProps } from "class-variance-authority";
import type { ButtonHTMLAttributes } from "react";
import { cn } from "#/lib/cn";

const button = cva(
	"inline-flex items-center justify-center gap-2 rounded-md font-medium transition-colors cursor-pointer disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60",
	{
		variants: {
			variant: {
				primary: "bg-accent text-accent-fg hover:bg-accent/90",
				secondary:
					"border border-border bg-elevated text-fg hover:bg-elevated/70",
				ghost: "text-muted hover:bg-elevated hover:text-fg",
				danger: "bg-error text-white hover:bg-error/90",
			},
			size: {
				sm: "h-8 px-3 text-sm",
				md: "h-9 px-4 text-sm",
				lg: "h-10 px-5",
			},
		},
		defaultVariants: { variant: "primary", size: "md" },
	},
);

export interface ButtonProps
	extends ButtonHTMLAttributes<HTMLButtonElement>,
		VariantProps<typeof button> {}

export function Button({
	className,
	variant,
	size,
	type,
	...props
}: ButtonProps) {
	return (
		<button
			type={type ?? "button"}
			className={cn(button({ variant, size }), className)}
			{...props}
		/>
	);
}
