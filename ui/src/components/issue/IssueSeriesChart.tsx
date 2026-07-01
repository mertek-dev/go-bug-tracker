import { useEffect, useState } from "react";
import { Bars } from "#/components/issue/Bars";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { api, type IssueSeries } from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

const PERIODS: { minutes: number; label: () => string }[] = [
	{ minutes: 1440, label: () => m.period_24h() },
	{ minutes: 10080, label: () => m.period_7d() },
	{ minutes: 20160, label: () => m.period_14d() },
	{ minutes: 43200, label: () => m.period_30d() },
];

// Per-issue events + distinct-users-affected over a selectable window. On wide
// screens the two charts sit side by side; the backend buckets hourly for short
// windows and daily for long ones.
export function IssueSeriesChart({
	issueId,
	headerClass,
}: {
	issueId: string;
	headerClass?: string;
}) {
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
			<div
				className={cn(
					"mb-3 flex items-center justify-between gap-3",
					headerClass,
				)}
			>
				<h2 className="font-medium text-sm">{m.issue_series_title()}</h2>
				<div className="flex gap-1 rounded-md border border-border p-0.5">
					{PERIODS.map((p) => (
						<Button
							key={p.minutes}
							size="sm"
							variant={p.minutes === minutes ? "secondary" : "ghost"}
							className="h-6 px-2 text-[11px]"
							onClick={() => setMinutes(p.minutes)}
						>
							{p.label()}
						</Button>
					))}
				</div>
			</div>
			<div className="grid gap-4 lg:grid-cols-2">
				<Card className="p-3">
					<div className="mb-1 text-muted-foreground text-xs">
						{m.issue_series_events()}
					</div>
					<Bars slots={eventSlots} daily={daily} heightPx={104} axes />
				</Card>
				<Card className="p-3">
					<div className="mb-1 text-muted-foreground text-xs">
						{m.issue_series_users()}
						{totalUsers > 0 ? ` · ${totalUsers.toLocaleString()}` : ""}
					</div>
					<Bars
						slots={userSlots}
						daily={daily}
						heightPx={104}
						axes
						color="var(--color-success)"
						countLabel={(n) => m.issue_series_user_count({ count: n })}
					/>
				</Card>
			</div>
		</section>
	);
}
