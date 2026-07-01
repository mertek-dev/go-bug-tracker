import type { ComponentType, ReactNode } from "react";
import {
	Empty,
	EmptyContent,
	EmptyDescription,
	EmptyHeader,
	EmptyMedia,
	EmptyTitle,
} from "#/components/ui/empty";
import { cn } from "#/lib/cn";

// A page/section empty-state on the shadcn Empty primitive, styled as the app's
// standard bordered card. `children` render as EmptyContent (e.g. an action button).
export function EmptyState({
	icon: Icon,
	title,
	description,
	className,
	children,
}: {
	icon?: ComponentType<{ className?: string }>;
	title: ReactNode;
	description?: ReactNode;
	className?: string;
	children?: ReactNode;
}) {
	return (
		<Empty
			className={cn(
				"rounded-xl border border-border bg-card shadow-sm",
				className,
			)}
		>
			<EmptyHeader>
				{Icon ? (
					<EmptyMedia variant="icon">
						<Icon />
					</EmptyMedia>
				) : null}
				<EmptyTitle>{title}</EmptyTitle>
				{description ? (
					<EmptyDescription>{description}</EmptyDescription>
				) : null}
			</EmptyHeader>
			{children ? <EmptyContent>{children}</EmptyContent> : null}
		</Empty>
	);
}
