import type { ReactNode } from "react";
import { Card, CardContent, CardHeader, CardTitle } from "#/components/ui/card";
import { cn } from "#/lib/cn";

// A titled Card used for the issue-detail right rail (Details, Activity, People,
// Comments, Suspect commits/flags, Similar issues) so the rail reads as a
// cohesive stack of cards rather than plain sections.
export function RailSection({
	title,
	action,
	contentClassName,
	children,
}: {
	title: string;
	action?: ReactNode;
	contentClassName?: string;
	children: ReactNode;
}) {
	return (
		<Card className="mt-6">
			<CardHeader className="flex-row items-center justify-between gap-2 space-y-0">
				<CardTitle className="text-sm">{title}</CardTitle>
				{action}
			</CardHeader>
			<CardContent className={cn("text-sm", contentClassName)}>
				{children}
			</CardContent>
		</Card>
	);
}
