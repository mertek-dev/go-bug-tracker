import { useEffect, useState } from "react";
import { RailSection } from "#/components/issue/RailSection";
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
		<RailSection title={m.issue_feedback()} contentClassName="p-0">
			<div className="divide-y divide-border/60">
				{items.map((f) => (
					<div key={f.id} className="px-4 py-2 text-xs">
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
			</div>
		</RailSection>
	);
}
