import { cn } from "#/lib/cn";
import { monitorStatusColor, monitorStatusLabel } from "#/lib/monitorStatus";

// A pill showing a monitor / check-in / uptime status. `muted` greys it out for
// disabled monitors.
export function MonitorStatusBadge({
	status,
	muted,
}: {
	status: string;
	muted?: boolean;
}) {
	return (
		<span
			className={cn(
				"inline-flex items-center rounded-full px-2 py-0.5 font-medium text-xs",
				muted ? "bg-accent text-muted-foreground" : monitorStatusColor(status),
			)}
		>
			{monitorStatusLabel(status)}
		</span>
	);
}
