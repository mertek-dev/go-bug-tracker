import { Link, type LinkProps } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { cn } from "#/lib/cn";

export interface Crumb {
	label: string;
	to?: LinkProps["to"];
	params?: LinkProps["params"];
	/** Render this crumb's label in a monospace font (e.g. a release version). */
	mono?: boolean;
}

// The breadcrumb trail doubles as the page heading: it renders as the page's
// single <h1>, with the last item as the current page (bold, foreground) and
// earlier items as muted links leading up to it.
export function Breadcrumbs({ items }: { items: Crumb[] }) {
	return (
		<h1
			aria-label={items.map((c) => c.label).join(" / ")}
			className="flex min-w-0 items-center gap-1.5 font-semibold text-sm"
		>
			{items.map((c, i) => {
				const last = i === items.length - 1;
				return (
					<span
						// biome-ignore lint/suspicious/noArrayIndexKey: a breadcrumb trail is a fixed ordered list; position is the identity
						key={`${c.label}-${i}`}
						className="flex min-w-0 items-center gap-1.5"
					>
						{i > 0 ? (
							<ChevronRight className="size-3.5 shrink-0 font-normal text-muted/50" />
						) : null}
						{c.to && !last ? (
							<Link
								to={c.to}
								params={c.params}
								className={cn(
									"truncate font-normal text-muted hover:text-fg",
									c.mono && "font-mono",
								)}
							>
								{c.label}
							</Link>
						) : (
							<span
								className={cn(
									"truncate",
									last ? "text-fg" : "font-normal text-muted",
									c.mono && "font-mono",
								)}
							>
								{c.label}
							</span>
						)}
					</span>
				);
			})}
		</h1>
	);
}
