import type { ReactNode } from "react";
import { Label } from "#/components/ui/label";

export function Field({
	id,
	label,
	hint,
	required,
	children,
}: {
	id: string;
	label: string;
	hint?: ReactNode;
	required?: boolean;
	children: ReactNode;
}) {
	return (
		<div className="space-y-1.5">
			<Label htmlFor={id}>
				{label}
				{required ? (
					<span className="ml-0.5 text-error" aria-hidden="true">
						*
					</span>
				) : null}
			</Label>
			{children}
			{hint ? <p className="text-muted-foreground text-xs">{hint}</p> : null}
		</div>
	);
}
