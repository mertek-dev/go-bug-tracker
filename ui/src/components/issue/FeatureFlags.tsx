import { Card } from "#/components/ui/card";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

export interface FlagEval {
	flag: string;
	result: unknown;
}

// Feature-flag evaluations captured on the event (Sentry's contexts.flags.values
// = [{flag, result}]). Boolean results render as on/off badges. Hidden when empty.
export function FeatureFlags({ flags }: { flags: FlagEval[] }) {
	if (flags.length === 0) return null;
	return (
		<section className="mt-6">
			<h2 className="mb-2 font-medium text-sm">{m.issue_feature_flags()}</h2>
			<Card className="divide-y divide-border">
				{flags.map((f) => (
					<div
						key={f.flag}
						className="flex items-center justify-between gap-3 px-3 py-1.5 text-xs"
					>
						<span className="min-w-0 flex-1 truncate font-mono text-foreground">
							{f.flag}
						</span>
						<FlagBadge result={f.result} />
					</div>
				))}
			</Card>
		</section>
	);
}

function FlagBadge({ result }: { result: unknown }) {
	if (typeof result === "boolean") {
		return (
			<span
				className={cn(
					"shrink-0 rounded-sm px-1.5 py-0.5 font-medium",
					result
						? "bg-success/15 text-success"
						: "bg-accent text-muted-foreground",
				)}
			>
				{result ? m.flag_on() : m.flag_off()}
			</span>
		);
	}
	return (
		<span className="shrink-0 font-mono text-muted-foreground">
			{String(result)}
		</span>
	);
}
