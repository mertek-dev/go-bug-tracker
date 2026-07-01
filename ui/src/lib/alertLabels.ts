import type { AlertChannelType, AlertTrigger } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const TRIGGERS: AlertTrigger[] = [
	"new_issue",
	"regression",
	"unmute",
	"volume_spike",
	"monitor_fail",
];

export const LEVELS = ["debug", "info", "warning", "error", "fatal"];

export function triggerLabel(t: string): string {
	switch (t) {
		case "new_issue":
			return m.alerts_trigger_new_issue();
		case "regression":
			return m.alerts_trigger_regression();
		case "unmute":
			return m.alerts_trigger_unmute();
		case "volume_spike":
			return m.alerts_trigger_volume_spike();
		case "monitor_fail":
			return m.alerts_trigger_monitor_fail();
		default:
			return t;
	}
}

export function channelTypeLabel(t: AlertChannelType | string): string {
	switch (t) {
		case "email":
			return m.alerts_channel_email();
		case "webhook":
			return m.alerts_channel_webhook();
		case "slack":
			return m.alerts_channel_slack();
		default:
			return t;
	}
}

export function deliveryStatusLabel(s: string): string {
	switch (s) {
		case "pending":
			return m.alerts_status_pending();
		case "sent":
			return m.alerts_status_sent();
		case "failed":
			return m.alerts_status_failed();
		default:
			return s;
	}
}

export function deliveryStatusColor(s: string): string {
	switch (s) {
		case "sent":
			return "text-success";
		case "failed":
			return "text-error";
		default:
			return "text-muted-foreground";
	}
}
