import { Flag } from "lucide-react";
import { useEffect, useState } from "react";
import { Card } from "#/components/ui/card";
import { api, type SuspectFlag } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

// strip surrounding quotes from a JSON string token for display ("\"x\"" → x).
function show(v: string): string {
	if (v.length >= 2 && v.startsWith('"') && v.endsWith('"')) {
		try {
			return JSON.parse(v) as string;
		} catch {
			return v;
		}
	}
	return v;
}

// "Suspect flags" — feature-flag changes that landed just before the issue first
// appeared (derived from event flag evaluations). Hidden when there are none.
export function SuspectFlags({ issueId }: { issueId: string }) {
	const [items, setItems] = useState<SuspectFlag[] | null>(null);
	useEffect(() => {
		let active = true;
		api
			.suspectFlags(issueId)
			.then((d) => active && setItems(d ?? []))
			.catch(() => active && setItems([]));
		return () => {
			active = false;
		};
	}, [issueId]);

	if (!items || items.length === 0) return null;
	return (
		<section className="mt-6">
			<h2 className="mb-2 font-medium text-sm">{m.issue_suspect_flags()}</h2>
			<Card className="divide-y divide-border">
				{items.map((f) => (
					<div
						key={`${f.flag}-${f.changed_at}`}
						className="flex items-start gap-2 px-3 py-2 text-xs"
					>
						<Flag className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
						<div className="min-w-0 flex-1">
							<div className="truncate font-mono text-foreground">{f.flag}</div>
							<div className="mt-0.5 text-muted-foreground">
								<span className="font-mono">{show(f.old_result)}</span>
								{" → "}
								<span className="font-mono text-foreground">
									{show(f.new_result)}
								</span>
								{" · "}
								{relativeTime(f.changed_at)}
							</div>
						</div>
					</div>
				))}
			</Card>
		</section>
	);
}
