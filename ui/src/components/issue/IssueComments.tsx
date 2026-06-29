import {
	type FormEvent,
	type KeyboardEvent,
	type ReactNode,
	useEffect,
	useRef,
	useState,
} from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
import { ApiError, api, type Comment, type User } from "#/lib/api";
import { cn } from "#/lib/cn";
import { mentionHandle, splitMentions } from "#/lib/mentions";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

// renderBody highlights @mentions inside a comment body.
function renderBody(body: string): ReactNode[] {
	return splitMentions(body).map((seg, i) =>
		seg.mention ? (
			// biome-ignore lint/suspicious/noArrayIndexKey: segments are positional
			<span key={i} className="font-medium text-accent">
				{seg.text}
			</span>
		) : (
			seg.text
		),
	);
}

export function IssueComments({ issueId }: { issueId: string }) {
	const [comments, setComments] = useState<Comment[]>([]);
	const [users, setUsers] = useState<User[]>([]);
	const [body, setBody] = useState("");
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	// @mention autocomplete state: the partial query + where it started.
	const [mention, setMention] = useState<{
		query: string;
		start: number;
		caret: number;
	} | null>(null);
	const [active, setActive] = useState(0);
	const taRef = useRef<HTMLTextAreaElement>(null);

	useEffect(() => {
		let alive = true;
		api
			.issueComments(issueId)
			.then((c) => alive && setComments(c ?? []))
			.catch(() => {});
		api
			.listUsers()
			.then((u) => alive && setUsers(u ?? []))
			.catch(() => {});
		return () => {
			alive = false;
		};
	}, [issueId]);

	const matches = mention
		? users
				.filter((u) => {
					const q = mention.query.toLowerCase();
					return (
						q === "" ||
						u.display_name.toLowerCase().includes(q) ||
						u.email.toLowerCase().includes(q)
					);
				})
				.slice(0, 6)
		: [];

	function detectMention(value: string, caret: number) {
		const before = value.slice(0, caret);
		const mm = before.match(/@([A-Za-z0-9._+-]*)$/);
		if (mm) {
			setMention({ query: mm[1], start: caret - mm[0].length, caret });
			setActive(0);
		} else {
			setMention(null);
		}
	}

	function onChange(e: React.ChangeEvent<HTMLTextAreaElement>) {
		setBody(e.target.value);
		detectMention(
			e.target.value,
			e.target.selectionStart ?? e.target.value.length,
		);
	}

	function pick(u: User) {
		if (!mention) return;
		const handle = mentionHandle(u.email, u.display_name);
		const next = `${body.slice(0, mention.start)}@${handle} ${body.slice(mention.caret)}`;
		setBody(next);
		setMention(null);
		const pos = mention.start + handle.length + 2; // after "@handle "
		requestAnimationFrame(() => {
			const ta = taRef.current;
			if (ta) {
				ta.focus();
				ta.setSelectionRange(pos, pos);
			}
		});
	}

	function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
		if (!mention || matches.length === 0) return;
		if (e.key === "ArrowDown") {
			e.preventDefault();
			setActive((i) => Math.min(i + 1, matches.length - 1));
		} else if (e.key === "ArrowUp") {
			e.preventDefault();
			setActive((i) => Math.max(i - 1, 0));
		} else if (e.key === "Enter" || e.key === "Tab") {
			e.preventDefault();
			pick(matches[active]);
		} else if (e.key === "Escape") {
			setMention(null);
		}
	}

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
			setMention(null);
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
									{renderBody(c.body)}
								</p>
							</div>
						</li>
					))}
				</ul>
			) : (
				<p className="mb-3 text-muted text-sm">{m.issue_comments_empty()}</p>
			)}

			<form onSubmit={submit} className="space-y-2">
				<div className="relative">
					<textarea
						ref={taRef}
						value={body}
						onChange={onChange}
						onKeyDown={onKeyDown}
						placeholder={m.issue_comment_placeholder()}
						rows={3}
						className={cn(
							"w-full resize-y rounded-md border border-border bg-bg px-3 py-2 text-fg text-sm",
							"placeholder:text-muted/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60",
						)}
					/>
					{mention && matches.length > 0 ? (
						<ul className="absolute z-10 mt-1 max-h-56 w-64 overflow-auto rounded-md border border-border bg-surface py-1 shadow-lg">
							{matches.map((u, i) => (
								<li key={u.id}>
									<button
										type="button"
										onMouseDown={(e) => {
											e.preventDefault();
											pick(u);
										}}
										className={cn(
											"flex w-full items-center gap-2 px-2.5 py-1.5 text-left text-sm",
											i === active ? "bg-elevated text-fg" : "text-muted",
										)}
									>
										<UserAvatar name={u.display_name || u.email} size={20} />
										<span className="truncate">{u.display_name}</span>
										<span className="truncate text-muted/70 text-xs">
											{u.email}
										</span>
									</button>
								</li>
							))}
						</ul>
					) : null}
				</div>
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
