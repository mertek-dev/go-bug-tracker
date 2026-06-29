import { Card } from "#/components/ui/card";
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
						<span className="shrink-0 text-muted text-xs">
							{m.issue_tag_values({ n: t.unique })}
						</span>
					</div>
					<ul className="space-y-1.5">
						{t.values.map((v) => (
							<li key={v.value} className="flex items-center gap-2">
								<span
									className="w-28 shrink-0 truncate text-xs"
									title={v.value}
								>
									{v.value || m.issue_tag_empty_value()}
								</span>
								<div className="h-2 flex-1 overflow-hidden rounded-full bg-elevated">
									<div
										className="h-full rounded-full bg-accent/70"
										style={{ width: `${Math.max(2, v.pct)}%` }}
									/>
								</div>
								<span className="w-16 shrink-0 text-right tabular-nums text-muted text-xs">
									{v.pct.toFixed(0)}%
								</span>
							</li>
						))}
						{t.unique > t.values.length ? (
							<li className="text-muted text-xs">
								{m.issue_tag_more({ n: t.unique - t.values.length })}
							</li>
						) : null}
					</ul>
				</Card>
			))}
		</div>
	);
}
