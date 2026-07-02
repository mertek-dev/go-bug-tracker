import { Card } from "#/components/ui/card";
import { Skeleton } from "#/components/ui/skeleton";

/**
 * Layout-matched loading placeholder for the issue-detail page. Mirrors the real
 * structure (header card, sticky sub-bar, two columns) so there's no content
 * jump when data arrives — preferred over a bare spinner for content loads.
 */
export function IssueDetailSkeleton() {
	return (
		<div className="p-3 sm:p-4" aria-busy="true" aria-live="polite">
			<Skeleton className="h-4 w-64 rounded-sm" /> {/* breadcrumb */}
			{/* header card */}
			<Card className="mt-3 p-4">
				<div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
					<div className="min-w-0 flex-1">
						<Skeleton className="h-6 w-40 rounded-sm" />
						<Skeleton className="mt-2 h-4 w-3/4 rounded-sm" />
						<div className="mt-3 flex gap-2">
							<Skeleton className="h-5 w-16 rounded-full" />
							<Skeleton className="h-5 w-14 rounded-full" />
						</div>
					</div>
					<div className="flex gap-6">
						<Skeleton className="h-10 w-14 rounded-sm" />
						<Skeleton className="h-10 w-14 rounded-sm" />
					</div>
				</div>
			</Card>
			{/* jump-nav strip */}
			<div className="mt-3 flex gap-2 overflow-hidden">
				{[64, 80, 56, 72, 60].map((w) => (
					<Skeleton key={w} className="h-7 rounded-full" style={{ width: w }} />
				))}
			</div>
			{/* two columns */}
			<div className="mt-6 lg:flex lg:gap-6">
				<div className="min-w-0 space-y-6 lg:flex-1">
					<div className="grid gap-4 sm:grid-cols-2">
						<Skeleton className="h-40 rounded-xl" />
						<Skeleton className="h-40 rounded-xl" />
					</div>
					<Skeleton className="h-24 rounded-xl" />
					<Skeleton className="h-64 rounded-xl" />
					<div className="grid gap-4 sm:grid-cols-2">
						<Skeleton className="h-32 rounded-xl" />
						<Skeleton className="h-32 rounded-xl" />
					</div>
				</div>
				<div className="mt-6 hidden w-[22rem] shrink-0 space-y-4 lg:mt-0 lg:block">
					<Skeleton className="h-40 rounded-xl" />
					<Skeleton className="h-28 rounded-xl" />
					<Skeleton className="h-32 rounded-xl" />
				</div>
			</div>
		</div>
	);
}
