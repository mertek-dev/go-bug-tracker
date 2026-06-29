import { Bell, BellOff } from "lucide-react";
import { useEffect, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { api, type IssuePeople as People, type Person } from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

// A horizontal stack of avatars with hover names; collapses the overflow to "+N".
function AvatarStack({ people, max = 8 }: { people: Person[]; max?: number }) {
	const shown = people.slice(0, max);
	const extra = people.length - shown.length;
	return (
		<div className="flex items-center">
			{shown.map((p) => (
				<span
					key={p.user_id}
					title={p.display_name || p.email}
					className="-ml-1.5 first:ml-0 rounded-full ring-2 ring-bg"
				>
					<UserAvatar name={p.display_name || p.email} size={24} />
				</span>
			))}
			{extra > 0 ? (
				<span className="-ml-1.5 flex size-6 items-center justify-center rounded-full bg-elevated text-[10px] text-muted ring-2 ring-bg">
					+{extra}
				</span>
			) : null}
		</div>
	);
}

// Seen-by + participants + a subscribe toggle for the current user. Marks the
// issue seen on mount so the viewer appears in the seen-by list.
export function IssuePeople({ issueId }: { issueId: string }) {
	const [people, setPeople] = useState<People | null>(null);
	const [busy, setBusy] = useState(false);

	useEffect(() => {
		let active = true;
		api
			.markIssueSeen(issueId)
			.catch(() => {})
			.then(() => api.issuePeople(issueId))
			.then((p) => active && setPeople(p))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [issueId]);

	async function toggle() {
		if (!people || busy) return;
		setBusy(true);
		const next = !people.subscribed;
		try {
			await api.setIssueSubscription(issueId, next);
			const refreshed = await api.issuePeople(issueId);
			setPeople(refreshed);
		} catch {
			// leave state unchanged on failure
		} finally {
			setBusy(false);
		}
	}

	if (!people) return null;

	return (
		<div className="mt-3 flex flex-wrap items-center gap-x-6 gap-y-2 text-xs">
			{people.participants.length > 0 ? (
				<div className="flex items-center gap-2">
					<span className="text-muted">{m.issue_participants()}</span>
					<AvatarStack people={people.participants} />
				</div>
			) : null}
			{people.viewers.length > 0 ? (
				<div className="flex items-center gap-2">
					<span className="text-muted">{m.issue_seen_by()}</span>
					<AvatarStack people={people.viewers} />
				</div>
			) : null}
			<button
				type="button"
				onClick={toggle}
				disabled={busy}
				className={cn(
					"inline-flex items-center gap-1.5 rounded-md border px-2 py-1 font-medium",
					people.subscribed
						? "border-accent/40 bg-accent/10 text-accent"
						: "border-border text-muted hover:bg-elevated/50",
				)}
			>
				{people.subscribed ? (
					<Bell className="size-3.5" />
				) : (
					<BellOff className="size-3.5" />
				)}
				{people.subscribed ? m.issue_subscribed() : m.issue_subscribe()}
			</button>
		</div>
	);
}
