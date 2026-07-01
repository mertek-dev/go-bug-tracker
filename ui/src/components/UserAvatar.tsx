import Avatar from "boring-avatars";
import { cn } from "#/lib/cn";

// Brand-tinted palette (accent · success · warning · fatal · info) so generated
// avatars feel native to the app.
const PALETTE = ["#5b8cff", "#22c55e", "#f59e0b", "#c026d3", "#3b82f6"];

/** Deterministic, dependency-free SVG avatar derived from a user's name/email. */
export function UserAvatar({
	name,
	size = 28,
	className,
}: {
	name: string;
	size?: number;
	className?: string;
}) {
	return (
		<span
			className={cn(
				"inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full align-middle leading-none",
				className,
			)}
			style={{ width: size, height: size }}
		>
			<Avatar name={name || "?"} size={size} variant="beam" colors={PALETTE} />
		</span>
	);
}
