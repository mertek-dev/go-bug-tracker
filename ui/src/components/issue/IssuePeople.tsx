import { UserAvatar } from "#/components/UserAvatar";
import { Tooltip } from "#/components/ui/tooltip";
import type { IssuePeople as People, Person } from "#/lib/api";
import { m } from "#/translate/messages.js";

// A horizontal stack of avatars with hover names; collapses the overflow to "+N".
function AvatarStack({ people, max = 8 }: { people: Person[]; max?: number }) {
	const shown = people.slice(0, max);
	const extra = people.length - shown.length;
	return (
		<div className="flex items-center">
			{shown.map((p) => (
				<Tooltip key={p.user_id} content={p.display_name || p.email}>
					<span className="-ml-1.5 first:ml-0 rounded-full ring-2 ring-bg">
						<UserAvatar name={p.display_name || p.email} size={24} />
					</span>
				</Tooltip>
			))}
			{extra > 0 ? (
				<span className="-ml-1.5 flex size-6 items-center justify-center rounded-full bg-accent text-[10px] text-muted-foreground ring-2 ring-bg">
					+{extra}
				</span>
			) : null}
		</div>
	);
}

// Presentational "People" panel: participants + seen-by stacks. The subscribe
// toggle and the data fetch live in the issue-detail route (the toggle moved to
// the header action bar), so this is now display-only.
export function IssuePeople({ people }: { people: People }) {
	if (people.participants.length === 0 && people.viewers.length === 0) {
		return (
			<p className="text-muted-foreground text-xs">{m.issue_people_empty()}</p>
		);
	}
	return (
		<div className="space-y-2 text-xs">
			{people.participants.length > 0 ? (
				<div className="flex items-center gap-2">
					<span className="w-16 shrink-0 text-muted-foreground">
						{m.issue_participants()}
					</span>
					<AvatarStack people={people.participants} />
				</div>
			) : null}
			{people.viewers.length > 0 ? (
				<div className="flex items-center gap-2">
					<span className="w-16 shrink-0 text-muted-foreground">
						{m.issue_seen_by()}
					</span>
					<AvatarStack people={people.viewers} />
				</div>
			) : null}
		</div>
	);
}
