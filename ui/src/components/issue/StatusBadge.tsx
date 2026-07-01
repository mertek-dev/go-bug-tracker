import { Badge } from "#/components/ui/badge";
import { m } from "#/translate/messages.js";

const STATUS: Record<string, { label: () => string; cls: string }> = {
	resolved: {
		label: () => m.issue_status_resolved(),
		cls: "border-transparent bg-success/15 text-success",
	},
	ignored: {
		label: () => m.issue_status_ignored(),
		cls: "border-transparent bg-accent text-muted-foreground",
	},
};

// Renders a badge for resolved/ignored; nothing for the default unresolved state.
export function StatusBadge({ status }: { status: string }) {
	const s = STATUS[status];
	if (!s) return null;
	return <Badge className={s.cls}>{s.label()}</Badge>;
}
