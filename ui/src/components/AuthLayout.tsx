import { Bug } from "lucide-react";
import type { ReactNode } from "react";
import { m } from "#/translate/messages.js";

export function AuthLayout({
	title,
	subtitle,
	children,
}: {
	title: string;
	subtitle?: string;
	children: ReactNode;
}) {
	return (
		<div className="grid min-h-screen place-items-center bg-bg px-4">
			<div className="w-full max-w-sm">
				<div className="mb-8 flex items-center gap-2">
					<div className="grid size-8 place-items-center rounded-md bg-accent-soft text-accent">
						<Bug className="size-4" />
					</div>
					<span className="font-semibold">{m.app_name()}</span>
				</div>
				<h1 className="text-xl font-semibold">{title}</h1>
				{subtitle ? (
					<p className="mt-1 text-sm text-muted">{subtitle}</p>
				) : null}
				<div className="mt-6">{children}</div>
			</div>
		</div>
	);
}
