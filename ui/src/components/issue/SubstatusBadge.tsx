import { Badge } from "#/components/ui/badge";
import type { Substatus } from "#/lib/api";
import { m } from "#/translate/messages.js";

// Triage substatus pill. Renders for the meaningful states (new / regressed /
// escalating, and the archive reopen-condition); "ongoing" and resolved show
// nothing, matching StatusBadge's "default state is silent" convention.
const SUBSTATUS: Partial<
	Record<Substatus, { label: () => string; cls: string }>
> = {
	new: {
		label: () => m.substatus_new(),
		cls: "border-transparent bg-primary/15 text-primary",
	},
	regressed: {
		label: () => m.substatus_regressed(),
		cls: "border-transparent bg-warning/15 text-warning",
	},
	escalating: {
		label: () => m.substatus_escalating(),
		cls: "border-transparent bg-error/15 text-error",
	},
	archived_until_escalating: {
		label: () => m.substatus_archived_until_escalating(),
		cls: "border-transparent bg-accent text-muted-foreground",
	},
	archived_until_condition_met: {
		label: () => m.substatus_archived_until_condition(),
		cls: "border-transparent bg-accent text-muted-foreground",
	},
	archived_forever: {
		label: () => m.substatus_archived_forever(),
		cls: "border-transparent bg-accent text-muted-foreground",
	},
};

export function SubstatusBadge({ substatus }: { substatus?: Substatus }) {
	const s = substatus ? SUBSTATUS[substatus] : undefined;
	if (!s) return null;
	return (
		<Badge className={s.cls} data-substatus={substatus}>
			{s.label()}
		</Badge>
	);
}
