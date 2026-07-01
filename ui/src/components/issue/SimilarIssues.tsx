import { Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { RailSection } from "#/components/issue/RailSection";
import { SeverityDot } from "#/components/issue/SeverityDot";
import { api, type Issue } from "#/lib/api";
import { formatCompact } from "#/lib/format";
import { m } from "#/translate/messages.js";

// "Similar issues" — same-type / same-culprit issues in the project (heuristic),
// shown on the issue detail. Hidden when there are none.
export function SimilarIssues({
	projectId,
	issueId,
}: {
	projectId: string;
	issueId: string;
}) {
	const [items, setItems] = useState<Issue[] | null>(null);
	useEffect(() => {
		let active = true;
		api
			.similarIssues(issueId)
			.then((d) => active && setItems(d ?? []))
			.catch(() => active && setItems([]));
		return () => {
			active = false;
		};
	}, [issueId]);

	if (!items || items.length === 0) return null;
	return (
		<RailSection title={m.issue_similar()} contentClassName="p-0">
			<ul className="divide-y divide-border/60">
				{items.map((i) => (
					<li key={i.id}>
						<Link
							to="/projects/$projectId/issues/$issueId"
							params={{ projectId, issueId: i.id }}
							className="flex items-center gap-2 px-4 py-2 text-xs hover:bg-accent"
						>
							<SeverityDot level={i.level} />
							<span className="shrink-0 font-medium text-foreground">
								{i.type}
							</span>
							<span className="min-w-0 flex-1 truncate text-muted-foreground">
								{i.value}
							</span>
							<span className="tabular shrink-0 text-muted-foreground">
								{formatCompact(i.times_seen)}
							</span>
						</Link>
					</li>
				))}
			</ul>
		</RailSection>
	);
}
