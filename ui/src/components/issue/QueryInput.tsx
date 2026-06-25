import { Search, X } from "lucide-react";
import {
	type KeyboardEvent,
	useEffect,
	useMemo,
	useRef,
	useState,
} from "react";
import { cn } from "#/lib/cn";
import {
	findSearchKey,
	SEARCH_KEYS,
	type SearchGroup,
	type SearchKey,
} from "#/lib/searchKeys";
import { m } from "#/translate/messages.js";

const GROUP_LABEL: Record<SearchGroup, () => string> = {
	issue: () => m.search_group_issue(),
	event: () => m.search_group_event(),
	error: () => m.search_group_error(),
	release: () => m.search_group_release(),
	user: () => m.search_group_user(),
	http: () => m.search_group_http(),
	device: () => m.search_group_device(),
	os: () => m.search_group_os(),
	geo: () => m.search_group_geo(),
	stack: () => m.search_group_stack(),
	sdk: () => m.search_group_sdk(),
	trace: () => m.search_group_trace(),
};

type Suggestion =
	| { kind: "key"; sk: SearchKey }
	| { kind: "value"; token: string; key: string; value: string };

// The search query as removable token chips + a free-text input with Sentry-style
// autosuggest. Tokens are "key:value" (is:unresolved, browser:chrome, …) or free
// words. Focusing the input suggests filter keys; after "key:" it suggests known
// values. Enter/Tab accepts the highlighted suggestion (or commits raw text);
// Backspace on empty removes the last chip.
export function QueryInput({
	tokens,
	onChange,
}: {
	tokens: string[];
	onChange: (tokens: string[]) => void;
}) {
	const [text, setText] = useState("");
	const [open, setOpen] = useState(false);
	const [active, setActive] = useState(0);
	const ref = useRef<HTMLDivElement>(null);
	const inputRef = useRef<HTMLInputElement>(null);

	const suggestions = useMemo<Suggestion[]>(() => {
		const colon = text.indexOf(":");
		if (colon < 0) {
			const q = text.trim().toLowerCase();
			return SEARCH_KEYS.filter((sk) => sk.key.toLowerCase().includes(q))
				.slice(0, 60)
				.map((sk) => ({ kind: "key", sk }));
		}
		const key = text.slice(0, colon);
		const v = text.slice(colon + 1).toLowerCase();
		const sk = findSearchKey(key);
		if (!sk?.values) return [];
		return sk.values
			.filter((val) => val.toLowerCase().includes(v))
			.map((val) => ({
				kind: "value",
				token: `${sk.key}:${val}`,
				key: sk.key,
				value: val,
			}));
	}, [text]);

	useEffect(() => {
		if (!open) return;
		function onDoc(e: MouseEvent) {
			if (ref.current && !ref.current.contains(e.target as Node))
				setOpen(false);
		}
		document.addEventListener("mousedown", onDoc);
		return () => document.removeEventListener("mousedown", onDoc);
	}, [open]);

	function commit(raw: string) {
		const t = raw.trim();
		if (t) onChange([...tokens, t]);
		setText("");
		setActive(0);
	}

	function accept(s: Suggestion) {
		if (s.kind === "key") {
			setText(`${s.sk.key}:`);
			setActive(0);
			setOpen(true);
			inputRef.current?.focus();
		} else {
			commit(s.token);
			setOpen(true);
		}
	}

	function onKey(e: KeyboardEvent<HTMLInputElement>) {
		if (e.key === "ArrowDown") {
			e.preventDefault();
			setOpen(true);
			setActive((i) => Math.min(i + 1, suggestions.length - 1));
		} else if (e.key === "ArrowUp") {
			e.preventDefault();
			setActive((i) => Math.max(i - 1, 0));
		} else if (e.key === "Enter") {
			e.preventDefault();
			if (open && suggestions[active]) accept(suggestions[active]);
			else if (text.trim()) commit(text);
		} else if (e.key === "Tab" && open && suggestions[active]) {
			e.preventDefault();
			accept(suggestions[active]);
		} else if (e.key === "Escape") {
			setOpen(false);
		} else if (e.key === "Backspace" && !text && tokens.length > 0) {
			onChange(tokens.slice(0, -1));
		}
	}

	return (
		<div ref={ref} className="relative flex flex-1">
			<div className="flex flex-1 items-center gap-2 rounded-md border border-border bg-bg px-2.5 py-1.5 focus-within:ring-2 focus-within:ring-accent/50">
				<Search className="size-4 shrink-0 text-muted" />
				<div className="flex flex-1 flex-wrap items-center gap-1">
					{tokens.map((tok, i) => (
						<Chip
							// biome-ignore lint/suspicious/noArrayIndexKey: tokens may repeat; position is the identity
							key={`${tok}-${i}`}
							token={tok}
							onRemove={() => onChange(tokens.filter((_, j) => j !== i))}
						/>
					))}
					<input
						ref={inputRef}
						value={text}
						onChange={(e) => {
							setText(e.target.value);
							setActive(0);
							setOpen(true);
						}}
						onFocus={() => setOpen(true)}
						onKeyDown={onKey}
						placeholder={tokens.length ? "" : m.query_placeholder()}
						className="min-w-[10ch] flex-1 bg-transparent text-sm outline-none placeholder:text-muted"
					/>
				</div>
				{tokens.length > 0 || text ? (
					<button
						type="button"
						aria-label={m.query_clear()}
						onClick={() => {
							onChange([]);
							setText("");
						}}
						className="shrink-0 cursor-pointer text-muted hover:text-fg"
					>
						<X className="size-4" />
					</button>
				) : null}
			</div>

			{open && suggestions.length > 0 ? (
				<ul className="absolute top-full left-0 z-30 mt-1 max-h-80 w-full min-w-[18rem] overflow-auto rounded-md border border-border bg-surface p-1 shadow-lg">
					{suggestions.map((s, i) => (
						<li key={s.kind === "key" ? s.sk.key : s.token}>
							<button
								type="button"
								// onMouseDown (not onClick) so the input keeps focus through the accept.
								onMouseDown={(e) => {
									e.preventDefault();
									accept(s);
								}}
								onMouseEnter={() => setActive(i)}
								className={cn(
									"flex w-full cursor-pointer items-center justify-between gap-3 rounded px-2 py-1.5 text-left text-sm",
									i === active ? "bg-elevated" : "hover:bg-elevated/60",
								)}
							>
								{s.kind === "key" ? (
									<>
										<span className="font-mono text-fg text-xs">
											{s.sk.key}
										</span>
										<span className="shrink-0 text-[10px] text-muted uppercase tracking-wide">
											{GROUP_LABEL[s.sk.group]()}
										</span>
									</>
								) : (
									<span className="font-mono text-xs">
										<span className="text-muted">{s.key}:</span>
										<span className="text-accent">{s.value}</span>
									</span>
								)}
							</button>
						</li>
					))}
				</ul>
			) : null}
		</div>
	);
}

function Chip({ token, onRemove }: { token: string; onRemove: () => void }) {
	const i = token.indexOf(":");
	const key = i > 0 ? token.slice(0, i) : "";
	const val = i > 0 ? token.slice(i + 1) : token;
	return (
		<span className="inline-flex items-center gap-1 rounded bg-elevated px-1.5 py-0.5 font-mono text-xs">
			{key ? <span className="text-muted">{key}</span> : null}
			<span className="text-accent">{val}</span>
			<button
				type="button"
				onClick={onRemove}
				aria-label={m.query_remove_token()}
				className="cursor-pointer text-muted hover:text-fg"
			>
				<X className="size-3" />
			</button>
		</span>
	);
}
