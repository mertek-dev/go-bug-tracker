// Maps an event level to its severity color (tokens from styles.css).
const SEVERITY_COLOR: Record<string, string> = {
	fatal: "text-fatal",
	error: "text-error",
	warning: "text-warning",
	info: "text-info",
	debug: "text-debug",
};

export function levelColor(level: string): string {
	return SEVERITY_COLOR[level] ?? "text-muted";
}
