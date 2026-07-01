import { useEffect, useState } from "react";
import { Bars } from "#/components/issue/Bars";
import { Card, CardContent, CardHeader, CardTitle } from "#/components/ui/card";
import { ToggleGroup, ToggleGroupItem } from "#/components/ui/toggle-group";
import { api, type IssueSeries } from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

// Compact labels ("24h"…"30d") so the segmented control fits on mobile; the
// long "Last 24 hours" phrasing stays in the DateRangeMenu dropdown.
const PERIODS: { minutes: number; label: () => string }[] = [
	{ minutes: 1440, label: () => m.period_short_24h() },
	{ minutes: 10080, label: () => m.period_short_7d() },
	{ minutes: 20160, label: () => m.period_short_14d() },
	{ minutes: 43200, label: () => m.period_short_30d() },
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
					"mb-3 flex flex-col items-start gap-2 sm:flex-row sm:items-center sm:justify-between sm:gap-3",
					headerClass,
				)}
			>
				<h2 className="font-medium text-sm">{m.issue_series_title()}</h2>
				<ToggleGroup
					type="single"
					variant="outline"
					size="sm"
					value={String(minutes)}
					onValueChange={(v) => v && setMinutes(Number(v))}
					className="max-w-full flex-wrap"
				>
					{PERIODS.map((p) => (
						<ToggleGroupItem
							key={p.minutes}
							value={String(p.minutes)}
							className="bg-card px-2.5 text-[11px]"
						>
							{p.label()}
						</ToggleGroupItem>
					))}
				</ToggleGroup>
			</div>
			<div className="grid gap-4 lg:grid-cols-2">
				<Card className="gap-2 py-4">
					<CardHeader className="pb-0">
						<CardTitle className="font-normal text-muted-foreground text-xs">
							{m.issue_series_events()}
						</CardTitle>
					</CardHeader>
					<CardContent>
						<Bars slots={eventSlots} daily={daily} heightPx={104} axes />
					</CardContent>
				</Card>
				<Card className="gap-2 py-4">
					<CardHeader className="pb-0">
						<CardTitle className="font-normal text-muted-foreground text-xs">
							{m.issue_series_users()}
							{totalUsers > 0 ? ` · ${totalUsers.toLocaleString()}` : ""}
						</CardTitle>
					</CardHeader>
					<CardContent>
						<Bars
							slots={userSlots}
							daily={daily}
							heightPx={104}
							axes
							color="var(--color-success)"
							countLabel={(n) => m.issue_series_user_count({ count: n })}
						/>
					</CardContent>
				</Card>
			</div>
		</section>
	);
}
