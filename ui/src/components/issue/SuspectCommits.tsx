import { GitCommitHorizontal } from "lucide-react";
import { useEffect, useState } from "react";
import { Card } from "#/components/ui/card";
import { Tooltip } from "#/components/ui/tooltip";
import { api, type SuspectCommit } from "#/lib/api";
import { m } from "#/translate/messages.js";

// "Suspect commits" — commits from the issue's first-seen release whose changed
// files match its in-app stack frames. Hidden when there are none.
export function SuspectCommits({ issueId }: { issueId: string }) {
	const [items, setItems] = useState<SuspectCommit[] | null>(null);
	useEffect(() => {
		let active = true;
		api
			.suspectCommits(issueId)
			.then((d) => active && setItems(d ?? []))
			.catch(() => active && setItems([]));
		return () => {
			active = false;
		};
	}, [issueId]);

	if (!items || items.length === 0) return null;
	return (
		<section className="mt-6">
			<h2 className="mb-2 font-medium text-sm">{m.issue_suspect_commits()}</h2>
			<Card className="divide-y divide-border">
				{items.map((c) => (
					<div key={c.sha} className="flex items-start gap-2 px-3 py-2 text-xs">
						<GitCommitHorizontal className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
						<div className="min-w-0 flex-1">
							<div className="truncate text-foreground">
								{c.message.split("\n")[0] || c.sha}
							</div>
							<div className="mt-0.5 flex items-center gap-1.5 text-muted-foreground">
								<span className="font-mono">{c.sha.slice(0, 7)}</span>
								{c.author_name ? <span>· {c.author_name}</span> : null}
								{c.matched_files.length > 0 ? (
									<Tooltip content={c.matched_files.join("\n")}>
										<span className="cursor-default">
											·{" "}
											{m.issue_suspect_files({ count: c.matched_files.length })}
										</span>
									</Tooltip>
								) : null}
							</div>
						</div>
					</div>
				))}
			</Card>
		</section>
	);
}
