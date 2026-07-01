import { useEffect, useState } from "react";
import { Card } from "#/components/ui/card";
import { api, type Feedback } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

// User feedback (crash-report / widget) tied to this issue's events. Hidden when
// there is none.
export function IssueFeedback({ issueId }: { issueId: string }) {
	const [items, setItems] = useState<Feedback[] | null>(null);
	useEffect(() => {
		let active = true;
		api
			.issueFeedback(issueId)
			.then((d) => active && setItems(d ?? []))
			.catch(() => active && setItems([]));
		return () => {
			active = false;
		};
	}, [issueId]);

	if (!items || items.length === 0) return null;
	return (
		<section className="mt-6">
			<h2 className="mb-2 font-medium text-sm">{m.issue_feedback()}</h2>
			<Card className="divide-y divide-border">
				{items.map((f) => (
					<div key={f.id} className="px-3 py-2 text-xs">
						<div className="flex items-baseline gap-2">
							<span className="font-medium text-foreground">
								{f.name || m.feedback_anonymous()}
							</span>
							{f.email ? (
								<span className="truncate text-muted-foreground">
									{f.email}
								</span>
							) : null}
							<span className="ml-auto shrink-0 text-muted-foreground">
								{relativeTime(f.created_at)}
							</span>
						</div>
						<p className="mt-0.5 whitespace-pre-wrap break-words text-foreground/90">
							{f.comments}
						</p>
					</div>
				))}
			</Card>
		</section>
	);
}
