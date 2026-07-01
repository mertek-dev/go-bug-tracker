import { ChevronDown } from "lucide-react";
import { PlatformBadge } from "#/components/issue/PlatformBadge";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { cn } from "#/lib/cn";
import { findPlatformByEvent, PLATFORMS } from "#/lib/platforms";

// A select whose options carry a platform brand icon + name. Renders as an
// input-styled trigger; the value is a PLATFORMS id (e.g. "node").
export function PlatformSelect({
	value,
	onChange,
	className,
}: {
	value: string;
	onChange: (id: string) => void;
	className?: string;
}) {
	const current = findPlatformByEvent(value);
	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				className={cn(
					"flex h-9 items-center justify-between gap-2 rounded-md border border-border bg-surface px-3 text-fg text-sm outline-none hover:border-accent/50 focus-visible:ring-2 focus-visible:ring-accent/50",
					className,
				)}
			>
				<span className="flex min-w-0 items-center gap-2">
					<PlatformBadge platform={current.id} size={16} />
					<span className="truncate">{current.name}</span>
				</span>
				<ChevronDown className="size-4 shrink-0 text-muted" />
			</DropdownMenuTrigger>
			<DropdownMenuContent
				align="start"
				className="max-h-80 min-w-[15rem] overflow-auto"
			>
				{PLATFORMS.map((p) => (
					<DropdownMenuItem
						key={p.id}
						onSelect={() => onChange(p.id)}
						className={p.id === current.id ? "text-fg" : "text-muted"}
					>
						<span className="flex w-4 justify-center">
							<PlatformBadge platform={p.id} size={16} />
						</span>
						{p.name}
					</DropdownMenuItem>
				))}
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
