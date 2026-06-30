import { Tooltip } from "#/components/ui/tooltip";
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
		<Tooltip content={level}>
			<span
				role="img"
				aria-label={level}
				className={cn(
					"inline-block size-2 shrink-0 rounded-full bg-current",
					levelColor(level),
					className,
				)}
			/>
		</Tooltip>
	);
}
