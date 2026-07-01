import { Card } from "#/components/ui/card";
import { Tooltip } from "#/components/ui/tooltip";
import type { GroupingInfo } from "#/lib/api";
import { m } from "#/translate/messages.js";

const METHOD_LABEL: Record<GroupingInfo["method"], () => string> = {
	default: () => m.grouping_method_default(),
	custom_fingerprint: () => m.grouping_method_custom(),
	synthetic: () => m.grouping_method_synthetic(),
	fingerprint_rule: () => m.grouping_method_rule(),
};

// "Why was this grouped" — the grouping method, the components that composed the
// grouping key, and the resulting fingerprint hash. Recomputed from the event.
export function GroupingInfoPanel({ grouping }: { grouping: GroupingInfo }) {
	return (
		<Card className="p-3">
			<div className="mb-2 flex items-center gap-2">
				<span className="text-muted-foreground text-xs">
					{m.grouping_method()}
				</span>
				<span className="rounded-sm bg-accent px-1.5 py-0.5 font-medium text-foreground text-xs">
					{METHOD_LABEL[grouping.method]()}
				</span>
			</div>
			<dl className="space-y-1">
				{grouping.components.map((c, i) => (
					<div
						// biome-ignore lint/suspicious/noArrayIndexKey: components are positional + names repeat
						key={`${c.name}-${i}`}
						className="flex justify-between gap-3 text-xs"
					>
						<dt className="shrink-0 text-muted-foreground">{c.name}</dt>
						<dd className="min-w-0 truncate font-mono text-foreground">
							{c.value}
						</dd>
					</div>
				))}
			</dl>
			<div className="mt-2 flex items-center justify-between gap-3 border-border border-t pt-2 text-xs">
				<span className="text-muted-foreground">{m.grouping_hash()}</span>
				<Tooltip content={grouping.hash}>
					<span className="cursor-default truncate font-mono text-muted-foreground">
						{grouping.hash.slice(0, 16)}…
					</span>
				</Tooltip>
			</div>
		</Card>
	);
}
