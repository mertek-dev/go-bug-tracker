import {
	CircleCheckIcon,
	InfoIcon,
	Loader2Icon,
	OctagonXIcon,
	TriangleAlertIcon,
} from "lucide-react";
import type { CSSProperties } from "react";
import { Toaster as Sonner, type ToasterProps } from "sonner";

// The app themes via <html data-theme="light">; the default (unset) is dark.
// (Replaces shadcn's next-themes dependency — this project doesn't use it.)
function currentTheme(): ToasterProps["theme"] {
	if (typeof document === "undefined") return "dark";
	return document.documentElement.getAttribute("data-theme") === "light"
		? "light"
		: "dark";
}

function Toaster({ ...props }: ToasterProps) {
	return (
		<Sonner
			theme={currentTheme()}
			className="toaster group"
			icons={{
				success: <CircleCheckIcon className="size-4" />,
				info: <InfoIcon className="size-4" />,
				warning: <TriangleAlertIcon className="size-4" />,
				error: <OctagonXIcon className="size-4" />,
				loading: <Loader2Icon className="size-4 animate-spin" />,
			}}
			style={
				{
					"--normal-bg": "var(--color-popover)",
					"--normal-text": "var(--color-popover-foreground)",
					"--normal-border": "var(--color-border)",
					"--border-radius": "var(--radius)",
				} as CSSProperties
			}
			{...props}
		/>
	);
}

export { Toaster };
