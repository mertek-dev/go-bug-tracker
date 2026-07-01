import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

const STATUS: Record<string, { label: () => string; cls: string }> = {
	resolved: {
		label: () => m.issue_status_resolved(),
		cls: "bg-success/15 text-success",
	},
	ignored: {
		label: () => m.issue_status_ignored(),
		cls: "bg-accent text-muted-foreground",
	},
};

// Renders a badge for resolved/ignored; nothing for the default unresolved state.
export function StatusBadge({ status }: { status: string }) {
	const s = STATUS[status];
	if (!s) return null;
	return (
		<span className={cn("rounded px-1.5 py-0.5 font-medium text-xs", s.cls)}>
			{s.label()}
		</span>
	);
}
