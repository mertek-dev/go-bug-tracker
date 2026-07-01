import { Link, type LinkProps } from "@tanstack/react-router";
import { ChevronRight, PanelLeft } from "lucide-react";
import { Button } from "#/components/ui/button";
import { Tooltip } from "#/components/ui/tooltip";
import { cn } from "#/lib/cn";
import { useMediaQuery } from "#/lib/useMediaQuery";
import { useNav } from "#/stores/nav";
import { m } from "#/translate/messages.js";

export interface Crumb {
	label: string;
	to?: LinkProps["to"];
	params?: LinkProps["params"];
	/** Render this crumb's label in a monospace font (e.g. a release version). */
	mono?: boolean;
}

// The breadcrumb trail doubles as the page heading: it renders as the page's
// single <h1>, with the last item as the current page (bold, foreground) and
// earlier items as muted links leading up to it. A nav toggle is always placed
// at the very start of the trail (this replaces a separate top bar): on desktop
// it collapses/expands the inline column, on mobile it opens the Drawer.
export function Breadcrumbs({ items }: { items: Crumb[] }) {
	const isDesktop = useMediaQuery("(min-width: 1024px)");
	const toggleCollapsed = useNav((s) => s.toggleCollapsed);
	const setMobileOpen = useNav((s) => s.setMobileOpen);

	return (
		<div className="flex min-w-0 items-center gap-1.5">
			<Tooltip content={m.nav_toggle_sidebar()}>
				<Button
					variant="ghost"
					size="icon-sm"
					aria-label={m.nav_toggle_sidebar()}
					className="-ml-1 shrink-0"
					onClick={() => (isDesktop ? toggleCollapsed() : setMobileOpen(true))}
				>
					<PanelLeft className="size-4" />
				</Button>
			</Tooltip>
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
								<ChevronRight className="size-3.5 shrink-0 font-normal text-muted-foreground/50" />
							) : null}
							{c.to && !last ? (
								<Link
									to={c.to}
									params={c.params}
									className={cn(
										"truncate font-normal text-muted-foreground hover:text-foreground",
										c.mono && "font-mono",
									)}
								>
									{c.label}
								</Link>
							) : (
								<span
									className={cn(
										"truncate",
										last
											? "text-foreground"
											: "font-normal text-muted-foreground",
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
		</div>
	);
}
