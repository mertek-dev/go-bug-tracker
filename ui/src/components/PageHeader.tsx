import type { ReactNode } from "react";
import { Breadcrumbs, type Crumb } from "#/components/Breadcrumbs";
import { cn } from "#/lib/cn";
import { useDocumentTitle } from "#/lib/useDocumentTitle";

// Standard page header: the breadcrumb trail acts as the <h1> (its last item is
// the current page), with optional subtitle + actions. Sets the document title
// from the last crumb (or `docTitle`), suffixed with `docContext` (the project
// name) — e.g. "Issues — sample-project — Go Bug Tracker".
export function PageHeader({
	crumbs,
	actions,
	subtitle,
	className,
	docTitle,
	docContext,
}: {
	crumbs: Crumb[];
	actions?: ReactNode;
	subtitle?: ReactNode;
	className?: string;
	docTitle?: string;
	docContext?: string;
}) {
	useDocumentTitle(docTitle ?? crumbs[crumbs.length - 1]?.label, docContext);
	// The breadcrumb trail renders in the SiteHeader (top bar), so Breadcrumbs
	// only publishes to the store — it draws nothing inline. When a page has no
	// subtitle or actions there's nothing to show here, so skip the wrapper
	// entirely; otherwise its `mb-5` would leave an empty gap at the top.
	if (!subtitle && !actions) {
		return <Breadcrumbs items={crumbs} />;
	}
	return (
		<div className={cn("mb-5", className)}>
			<div className="flex items-start justify-between gap-3">
				<div className="min-w-0">
					<Breadcrumbs items={crumbs} />
					{subtitle ? (
						<div className="mt-1 text-muted-foreground text-sm">{subtitle}</div>
					) : null}
				</div>
				{actions ? (
					<div className="flex shrink-0 items-center gap-2">{actions}</div>
				) : null}
			</div>
		</div>
	);
}
