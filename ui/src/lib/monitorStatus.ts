import { m } from "#/translate/messages.js";

// Label + badge color for a monitor/check-in/result status.
export function monitorStatusLabel(s: string): string {
	const map: Record<string, string> = {
		ok: m.mon_status_ok(),
		missed: m.mon_status_missed(),
		timeout: m.mon_status_timeout(),
		error: m.mon_status_error(),
		up: m.mon_status_up(),
		down: m.mon_status_down(),
		in_progress: m.mon_status_unknown(),
	};
	return map[s] ?? m.mon_status_unknown();
}

export function isHealthy(s: string): boolean {
	return s === "ok" || s === "up";
}

// Status-page label: "Operational" when healthy, else the specific status.
export function monitorStatusText(s: string): string {
	return isHealthy(s) ? m.monitor_operational() : monitorStatusLabel(s);
}

// Foreground color for the status-page label (no pill).
export function monitorStatusTextColor(s: string): string {
	switch (s) {
		case "ok":
		case "up":
			return "text-success";
		case "timeout":
			return "text-warning";
		case "unknown":
		case "in_progress":
			return "text-muted";
		default:
			return "text-error";
	}
}

// Bar color for a single check on the detail page (uptime poll or cron check-in).
export function checkBarColor(s: string): string {
	switch (s) {
		case "ok":
		case "up":
			return "bg-success";
		case "timeout":
			return "bg-warning";
		case "in_progress":
			return "bg-info";
		case "nodata":
			return "bg-border";
		default: // down | error | missed
			return "bg-error";
	}
}

// Bar color for the uptime status-page chart.
export function uptimeBarColor(s: string): string {
	switch (s) {
		case "up":
			return "bg-success";
		case "degraded":
			return "bg-warning";
		case "down":
			return "bg-error";
		default:
			return "bg-border";
	}
}

export function monitorStatusColor(s: string): string {
	switch (s) {
		case "ok":
		case "up":
			return "bg-success/15 text-success";
		case "missed":
		case "down":
		case "error":
			return "bg-error/15 text-error";
		case "timeout":
			return "bg-warning/15 text-warning";
		default:
			return "bg-elevated text-muted";
	}
}
