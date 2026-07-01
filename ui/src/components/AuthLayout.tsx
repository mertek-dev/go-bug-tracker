import { Bug } from "lucide-react";
import type { ReactNode } from "react";
import {
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
} from "#/components/ui/card";
import { m } from "#/translate/messages.js";

// Two-column auth chrome modeled on shadcn's `login-02` block: a brand mark
// top-left with the centered form beneath it on the left, and a decorative
// full-height cover panel on the right (hidden below `lg`). The cover is a
// self-contained branded gradient rather than an <img> so it works under the
// app's strict CSP (no external image host).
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
		<div className="grid min-h-svh lg:grid-cols-2">
			<div className="flex flex-col gap-4 p-6 md:p-10">
				<div className="flex flex-1 items-center justify-center">
					<Card className="w-full max-w-sm">
						<CardHeader className="text-center">
							<CardTitle className="text-2xl">{title}</CardTitle>
							{subtitle ? (
								<CardDescription className="text-balance">
									{subtitle}
								</CardDescription>
							) : null}
						</CardHeader>
						<CardContent>{children}</CardContent>
					</Card>
				</div>
			</div>
			<div className="relative hidden overflow-hidden bg-muted lg:block">
				<div className="absolute inset-0 bg-gradient-to-br from-primary/10 via-muted to-muted" />
				<div className="relative flex h-full flex-col items-center justify-center gap-6 p-10 text-center">
					<div className="grid size-16 place-items-center rounded-2xl bg-primary text-primary-foreground shadow-lg">
						<Bug className="size-8" />
					</div>
					<div className="flex flex-col gap-2">
						<h2 className="font-semibold text-2xl">{m.app_name()}</h2>
						<p className="max-w-sm text-balance text-muted-foreground text-sm">
							{m.auth_panel_tagline()}
						</p>
					</div>
				</div>
			</div>
		</div>
	);
}
