// Maps an event level to its severity color (tokens from styles.css).
const SEVERITY_COLOR: Record<string, string> = {
	fatal: "text-fatal",
	error: "text-error",
	warning: "text-warning",
	info: "text-info",
	debug: "text-debug",
};

export function levelColor(level: string): string {
	return SEVERITY_COLOR[level] ?? "text-muted-foreground";
}

// The issue-list level bar only flags the levels worth triaging at a glance:
// red for errors (and fatal), orange for warnings; nothing for info/debug
// (so the two severities that matter stand apart instead of a wall of similar
// reddish bars). Returns a background class, or null for "no indicator".
const LEVEL_BAR: Record<string, string> = {
	fatal: "bg-error",
	error: "bg-error",
	warning: "bg-yellow-500",
};

export function levelBarColor(level: string): string | null {
	return LEVEL_BAR[level] ?? null;
}
