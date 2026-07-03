import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { Separator } from "#/components/ui/separator";
import { SidebarTrigger } from "#/components/ui/sidebar";
import { Skeleton } from "#/components/ui/skeleton";
import { cn } from "#/lib/cn";
import { useHeader } from "#/stores/header";

// Slim top bar inside the SidebarInset: the sidebar toggle + the current page's
// breadcrumb trail (which doubles as the page <h1>). Sticky so the toggle stays
// reachable as content scrolls. Mirrors shadcn dashboard-01's SiteHeader.
export function SiteHeader() {
	const crumbs = useHeader((s) => s.crumbs);
	const lastCrumb = crumbs[crumbs.length - 1];
	// Nearest ancestor with a link — the target the mobile ellipsis navigates to.
	const mobileParent = [...crumbs.slice(0, -1)].reverse().find((c) => c.to);
	return (
		<header className="sticky top-0 z-10 flex h-12 shrink-0 items-center gap-2 border-border border-b bg-card px-3">
			<SidebarTrigger className="-ml-1" />
			<Separator
				orientation="vertical"
				className="mr-1 data-[orientation=vertical]:h-4"
			/>
			<h1
				aria-label={crumbs
					.map((c) => c.label)
					.filter(Boolean)
					.join(" / ")}
				className="flex min-w-0 items-center gap-1.5 font-semibold text-sm"
			>
				{/* Mobile: collapse ancestors to an ellipsis (linking to the parent),
				    showing only the current page. */}
				{lastCrumb ? (
					<span className="flex min-w-0 items-center gap-1.5 sm:hidden">
						{crumbs.length > 1 ? (
							<>
								{mobileParent?.to ? (
									<Link
										to={mobileParent.to}
										params={mobileParent.params}
										aria-label={mobileParent.label}
										className="shrink-0 font-normal text-muted-foreground hover:text-foreground"
									>
										…
									</Link>
								) : (
									<span className="shrink-0 font-normal text-muted-foreground">
										…
									</span>
								)}
								<ChevronRight className="size-3.5 shrink-0 font-normal text-muted-foreground/50" />
							</>
						) : null}
						{!lastCrumb.label ? (
							<Skeleton className="h-4 w-24 rounded-sm" />
						) : (
							<span
								className={cn(
									"truncate text-foreground",
									lastCrumb.mono && "font-mono",
								)}
							>
								{lastCrumb.label}
							</span>
						)}
					</span>
				) : null}

				{/* Desktop: the full trail. */}
				<span className="hidden min-w-0 items-center gap-1.5 sm:flex">
					{crumbs.map((c, i) => {
						const last = i === crumbs.length - 1;
						return (
							<span
								// biome-ignore lint/suspicious/noArrayIndexKey: a breadcrumb trail is a fixed ordered list; position is the identity
								key={`${c.label}-${i}`}
								className="flex min-w-0 items-center gap-1.5"
							>
								{i > 0 ? (
									<ChevronRight className="size-3.5 shrink-0 font-normal text-muted-foreground/50" />
								) : null}
								{!c.label ? (
									<Skeleton className="h-4 w-24 rounded-sm" />
								) : c.to && !last ? (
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
				</span>
			</h1>
		</header>
	);
}
