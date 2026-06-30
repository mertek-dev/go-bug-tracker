import { Tooltip } from "#/components/ui/tooltip";
import { findPlatformByEvent } from "#/lib/platforms";

/**
 * Brand icon for an issue's platform/runtime (Node.js, Python, …) with the
 * platform name as a hover tooltip. Unknown platforms fall back to a generic
 * code icon. Brand colors are used unless the logo is too dark for the theme
 * (the platform's `mono` flag), in which case it inherits the text color.
 */
export function PlatformBadge({
	platform,
	size = 14,
	className,
}: {
	platform?: string;
	size?: number;
	className?: string;
}) {
	if (!platform) return null;
	const p = findPlatformByEvent(platform);
	const Icon = p.Icon;
	return (
		<Tooltip content={p.name}>
			<span role="img" className={className} aria-label={p.name}>
				<Icon size={size} color={p.mono ? "currentColor" : "default"} />
			</span>
		</Tooltip>
	);
}
