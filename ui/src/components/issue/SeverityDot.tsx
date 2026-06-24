import { cn } from "#/lib/cn";
import { levelColor } from "#/lib/severity";

export function SeverityDot({
	level,
	className,
}: {
	level: string;
	className?: string;
}) {
	return (
		<span
			role="img"
			title={level}
			aria-label={level}
			className={cn(
				"inline-block size-2 shrink-0 rounded-full bg-current",
				levelColor(level),
				className,
			)}
		/>
	);
}
