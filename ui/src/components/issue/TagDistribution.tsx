import { Card } from "#/components/ui/card";
import { Progress } from "#/components/ui/progress";
import { Tooltip } from "#/components/ui/tooltip";
import type { IssueTagKey } from "#/lib/api";
import { m } from "#/translate/messages.js";

// Per-tag-key value distribution for an issue: each key shows its values as
// percentage bars (share of the issue's events), computed server-side from the
// durable issue_tags rollup (so it survives event eviction).
export function TagDistribution({ tags }: { tags: IssueTagKey[] }) {
	if (tags.length === 0) return null;
	return (
		<div className="grid gap-3 sm:grid-cols-2">
			{tags.map((t) => (
				<Card key={t.key} className="p-3">
					<div className="mb-2 flex items-baseline justify-between gap-2">
						<span className="truncate font-medium font-mono text-sm">
							{t.key}
						</span>
						<span className="shrink-0 text-muted-foreground text-xs">
							{m.issue_tag_values({ n: t.unique })}
						</span>
					</div>
					<ul className="space-y-1.5">
						{t.values.map((v) => (
							<li key={v.value} className="flex items-center gap-2">
								<Tooltip content={v.value || m.issue_tag_empty_value()}>
									<span className="w-28 shrink-0 truncate text-xs">
										{v.value || m.issue_tag_empty_value()}
									</span>
								</Tooltip>
								<Progress
									value={Math.max(2, v.pct)}
									className="h-2 flex-1"
									indicatorClassName="bg-primary/70"
								/>
								<span className="w-16 shrink-0 text-right tabular-nums text-muted-foreground text-xs">
									{v.pct.toFixed(0)}%
								</span>
							</li>
						))}
						{t.unique > t.values.length ? (
							<li className="text-muted-foreground text-xs">
								{m.issue_tag_more({ n: t.unique - t.values.length })}
							</li>
						) : null}
					</ul>
				</Card>
			))}
		</div>
	);
}
