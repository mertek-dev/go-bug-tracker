import { type FormEvent, useEffect, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
import { ApiError, api, type Comment } from "#/lib/api";
import { cn } from "#/lib/cn";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

export function IssueComments({ issueId }: { issueId: string }) {
	const [comments, setComments] = useState<Comment[]>([]);
	const [body, setBody] = useState("");
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.issueComments(issueId)
			.then((c) => active && setComments(c ?? []))
			.catch(() => {});
		return () => {
			active = false;
		};
	}, [issueId]);

	async function submit(e: FormEvent) {
		e.preventDefault();
		const text = body.trim();
		if (!text || busy) return;
		setBusy(true);
		setError("");
		try {
			const created = await api.addComment(issueId, text);
			setComments((prev) => [...prev, created]);
			setBody("");
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	return (
		<section className="mt-6">
			<h2 className="mb-3 font-medium text-sm">{m.issue_comments()}</h2>

			{comments.length > 0 ? (
				<ul className="mb-4 space-y-3">
					{comments.map((c) => (
						<li key={c.id} className="flex gap-2.5 text-sm">
							<UserAvatar name={c.author_name} size={28} className="mt-0.5" />
							<div className="min-w-0 flex-1">
								<div className="flex items-baseline gap-2">
									<span className="font-medium text-fg">{c.author_name}</span>
									<span className="text-muted text-xs">
										{relativeTime(c.created_at)}
									</span>
								</div>
								<p className="mt-0.5 whitespace-pre-wrap break-words text-fg/90">
									{c.body}
								</p>
							</div>
						</li>
					))}
				</ul>
			) : (
				<p className="mb-3 text-muted text-sm">{m.issue_comments_empty()}</p>
			)}

			<form onSubmit={submit} className="space-y-2">
				<textarea
					value={body}
					onChange={(e) => setBody(e.target.value)}
					placeholder={m.issue_comment_placeholder()}
					rows={3}
					className={cn(
						"w-full resize-y rounded-md border border-border bg-bg px-3 py-2 text-fg text-sm",
						"placeholder:text-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60",
					)}
				/>
				{error ? <p className="text-error text-xs">{error}</p> : null}
				<div className="flex justify-end">
					<Button type="submit" size="sm" disabled={busy || body.trim() === ""}>
						{m.issue_comment_submit()}
					</Button>
				</div>
			</form>
		</section>
	);
}
