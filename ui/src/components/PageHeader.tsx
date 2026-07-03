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
	if (!subtitle && !actions) {
		return <Breadcrumbs items={crumbs} />;
	}
	return (
		<>
			<Breadcrumbs items={crumbs} />
			<div className={cn("mb-5", !actions && "max-sm:hidden", className)}>
				<div className="flex items-start justify-between gap-3">
					<div className="min-w-0">
						{subtitle ? (
							<div className="mt-1 hidden text-muted-foreground text-sm sm:block">
								{subtitle}
							</div>
						) : null}
					</div>
					{actions ? (
						<div className="flex shrink-0 items-center gap-2">{actions}</div>
					) : null}
				</div>
			</div>
		</>
	);
}
