import { Loader2 } from "lucide-react";
import { cn } from "#/lib/cn";

export function Spinner({ className }: { className?: string }) {
	return (
		<Loader2
			className={cn("size-5 animate-spin text-muted-foreground", className)}
			aria-label="Loading"
		/>
	);
}

export function FullscreenSpinner() {
	return (
		<div className="grid min-h-screen place-items-center bg-background">
			<Spinner className="size-6" />
		</div>
	);
}
