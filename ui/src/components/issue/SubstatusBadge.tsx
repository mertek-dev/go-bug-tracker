import type { Substatus } from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

// Triage substatus pill. Renders for the meaningful states (new / regressed /
// escalating, and the archive reopen-condition); "ongoing" and resolved show
// nothing, matching StatusBadge's "default state is silent" convention.
const SUBSTATUS: Partial<
	Record<Substatus, { label: () => string; cls: string }>
> = {
	new: { label: () => m.substatus_new(), cls: "bg-primary/15 text-primary" },
	regressed: {
		label: () => m.substatus_regressed(),
		cls: "bg-warning/15 text-warning",
	},
	escalating: {
		label: () => m.substatus_escalating(),
		cls: "bg-danger/15 text-danger",
	},
	archived_until_escalating: {
		label: () => m.substatus_archived_until_escalating(),
		cls: "bg-accent text-muted-foreground",
	},
	archived_until_condition_met: {
		label: () => m.substatus_archived_until_condition(),
		cls: "bg-accent text-muted-foreground",
	},
	archived_forever: {
		label: () => m.substatus_archived_forever(),
		cls: "bg-accent text-muted-foreground",
	},
};

export function SubstatusBadge({ substatus }: { substatus?: Substatus }) {
	const s = substatus ? SUBSTATUS[substatus] : undefined;
	if (!s) return null;
	return (
		<span
			className={cn("rounded px-1.5 py-0.5 font-medium text-xs", s.cls)}
			data-substatus={substatus}
		>
			{s.label()}
		</span>
	);
}
