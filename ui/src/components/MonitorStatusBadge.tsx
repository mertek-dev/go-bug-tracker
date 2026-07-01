import { Badge } from "#/components/ui/badge";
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
		<Badge
			className={cn(
				"rounded-full border-transparent",
				muted ? "bg-accent text-muted-foreground" : monitorStatusColor(status),
			)}
		>
			{monitorStatusLabel(status)}
		</Badge>
	);
}
