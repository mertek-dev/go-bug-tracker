import { useEffect, useState } from "react";
import { Bars } from "#/components/issue/Bars";
import { api, type IssueSeries } from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

const PERIODS: { minutes: number; label: () => string }[] = [
	{ minutes: 1440, label: () => m.period_24h() },
	{ minutes: 10080, label: () => m.period_7d() },
	{ minutes: 20160, label: () => m.period_14d() },
	{ minutes: 43200, label: () => m.period_30d() },
];

// Per-issue events + distinct-users-affected over a selectable window. Two
// hoverable bar rows sharing the x-axis; the backend buckets hourly for short
// windows and daily for long ones.
export function IssueSeriesChart({ issueId }: { issueId: string }) {
	const [minutes, setMinutes] = useState(20160); // 14d
	const [data, setData] = useState<IssueSeries | null>(null);

	useEffect(() => {
		let active = true;
		setData(null);
		api
			.issueSeries(issueId, { since: Date.now() - minutes * 60_000 })
			.then((d) => active && setData(d))
			.catch(() => active && setData({ granularity: "hour", points: [] }));
		return () => {
			active = false;
		};
	}, [issueId, minutes]);

	const daily = data?.granularity === "day";
	const eventSlots =
		data?.points.map((p) => ({ startMs: p.start_ms, count: p.events })) ?? [];
	const userSlots =
		data?.points.map((p) => ({ startMs: p.start_ms, count: p.users })) ?? [];
	const totalUsers = data?.points.reduce((a, p) => a + p.users, 0) ?? 0;

	return (
		<section className="mt-6">
			<div className="mb-3 flex items-center justify-between gap-3">
				<h2 className="font-medium text-sm">{m.issue_series_title()}</h2>
				<div className="flex overflow-hidden rounded-md border border-border">
					{PERIODS.map((p) => (
						<button
							key={p.minutes}
							type="button"
							onClick={() => setMinutes(p.minutes)}
							className={cn(
								"px-2 py-1 text-[11px]",
								p.minutes === minutes
									? "bg-elevated text-fg"
									: "text-muted hover:bg-elevated/50",
							)}
						>
							{p.label()}
						</button>
					))}
				</div>
			</div>
			<div className="space-y-3">
				<div>
					<div className="mb-1 text-muted text-xs">
						{m.issue_series_events()}
					</div>
					<Bars slots={eventSlots} daily={daily} heightPx={48} />
				</div>
				<div>
					<div className="mb-1 text-muted text-xs">
						{m.issue_series_users()}
						{totalUsers > 0 ? ` · ${totalUsers.toLocaleString()}` : ""}
					</div>
					<Bars
						slots={userSlots}
						daily={daily}
						heightPx={48}
						barClassName="bg-success/60"
						countLabel={(n) => m.issue_series_user_count({ count: n })}
					/>
				</div>
			</div>
		</section>
	);
}
