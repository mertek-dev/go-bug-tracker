import { Search, X } from "lucide-react";
import {
	type KeyboardEvent,
	useEffect,
	useMemo,
	useRef,
	useState,
} from "react";
import { api } from "#/lib/api";
import { cn } from "#/lib/cn";
import {
	findSearchKey,
	isDataKey,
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
	tag: () => m.search_group_tag(),
};

// Short descriptions for the non-obvious filter keys (shown in the dropdown).
const KEY_DESC: Record<string, () => string> = {
	is: () => m.searchdesc_is(),
	has: () => m.searchdesc_has(),
	assigned: () => m.searchdesc_assigned(),
	age: () => m.searchdesc_age(),
	firstSeen: () => m.searchdesc_firstSeen(),
	lastSeen: () => m.searchdesc_lastSeen(),
	timesSeen: () => m.searchdesc_timesSeen(),
	userCount: () => m.searchdesc_userCount(),
	transaction: () => m.searchdesc_transaction(),
	environment: () => m.searchdesc_environment(),
	release: () => m.searchdesc_release(),
	level: () => m.searchdesc_level(),
};

type Suggestion =
	| { kind: "key"; sk: SearchKey }
	| { kind: "value"; token: string; key: string; value: string }
	| { kind: "text"; value: string };

// keyOf returns the key part of a "key:value" token ("" for a free word).
function keyOf(token: string): string {
	const i = token.indexOf(":");
	return i > 0 ? token.slice(0, i) : "";
}

// The search query as removable token chips + a free-text input with Sentry-style
// autosuggest. Tokens are "key:value" (is:unresolved, browser:chrome, …) or free
// words. Focusing the input suggests filter keys; after "key:" it suggests known
// values. Enter/Tab accepts the highlighted suggestion (or commits raw text);
// Backspace on empty removes the last chip.
export function QueryInput({
	tokens,
	onChange,
	projectId,
}: {
	tokens: string[];
	onChange: (tokens: string[]) => void;
	projectId?: string;
}) {
	const [text, setText] = useState("");
	const [caret, setCaret] = useState(0);
	const [open, setOpen] = useState(false);
	const [active, setActive] = useState(0);
	// Real tag values fetched for the current `key:` (data-backed completion).
	const [dynamic, setDynamic] = useState<{ key: string; values: string[] }>({
		key: "",
		values: [],
	});
	// The project's actual tag keys (custom tags + promoted context tags), so the
	// key dropdown suggests what's really filterable, not just the static catalog.
	const [projectKeys, setProjectKeys] = useState<string[]>([]);
	const ref = useRef<HTMLDivElement>(null);
	const inputRef = useRef<HTMLInputElement>(null);

	// Fetch the project's tag keys once per project (filtered client-side by the
	// typed prefix). Cheap: a single small list of key names.
	useEffect(() => {
		if (!projectId) {
			setProjectKeys([]);
			return;
		}
		api
			.tagKeys(projectId)
			.then((ks) => setProjectKeys(ks ?? []))
			.catch(() => {});
	}, [projectId]);

	// The token under the caret (bounded by spaces/parens) so suggestions are
	// caret-aware in a multi-term boolean query, not just for the trailing text.
	const word = useMemo(() => {
		const c = Math.min(caret, text.length);
		const isDelim = (ch: string) => ch === " " || ch === "(" || ch === ")";
		let start = c;
		while (start > 0 && !isDelim(text[start - 1])) start--;
		let end = c;
		while (end < text.length && !isDelim(text[end])) end++;
		return {
			start,
			end,
			full: text.slice(start, end),
			before: text.slice(start, c),
		};
	}, [text, caret]);

	// Negation-aware: a leading !/- is an operator, stripped for matching and
	// re-applied on accept.
	const negChar =
		word.before.startsWith("!") || word.before.startsWith("-")
			? word.before[0]
			: "";
	const bare = negChar ? word.before.slice(1) : word.before;
	const colon = bare.indexOf(":");
	const curKey = colon >= 0 ? bare.slice(0, colon) : "";
	const valPrefix = colon >= 0 ? bare.slice(colon + 1) : "";

	// Debounced fetch of real values for the key being typed.
	useEffect(() => {
		if (!projectId || colon < 0 || !isDataKey(curKey)) return;
		const t = setTimeout(() => {
			api
				.tagValues(projectId, curKey, valPrefix)
				.then((vals) => setDynamic({ key: curKey, values: vals ?? [] }))
				.catch(() => {});
		}, 180);
		return () => clearTimeout(t);
	}, [projectId, colon, curKey, valPrefix]);

	const suggestions = useMemo<Suggestion[]>(() => {
		if (colon < 0) {
			const q = bare.trim().toLowerCase();
			// Contextually skip keys already used as a chip (a second is:/level: etc.
			// would just AND to nothing).
			const used = new Set(tokens.map((t) => keyOf(t)).filter(Boolean));
			const catalog: Suggestion[] = SEARCH_KEYS.filter(
				(sk) => !used.has(sk.key) && sk.key.toLowerCase().includes(q),
			)
				.slice(0, 50)
				.map((sk) => ({ kind: "key", sk }));
			// Custom project tags not in the static catalog (region, scenario, …),
			// grouped under "Tags" so they autosuggest from real data too.
			const known = new Set(SEARCH_KEYS.map((s) => s.key.toLowerCase()));
			const custom: Suggestion[] = projectKeys
				.filter(
					(k) =>
						!known.has(k.toLowerCase()) &&
						!used.has(k) &&
						k.toLowerCase().includes(q),
				)
				.slice(0, 25)
				.map((k) => ({ kind: "key", sk: { key: k, group: "tag" } }));
			const keys = [...catalog, ...custom];
			// Offer a free-text/message search of the whole input.
			return text.trim()
				? [{ kind: "text", value: text.trim() }, ...keys]
				: keys;
		}
		const v = valPrefix.toLowerCase();
		// `has:` takes a filter key as its value.
		if (curKey === "has") {
			return SEARCH_KEYS.filter((sk) => sk.key.toLowerCase().includes(v))
				.slice(0, 40)
				.map((sk) => ({
					kind: "value",
					token: `has:${sk.key}`,
					key: "has",
					value: sk.key,
				}));
		}
		const sk = findSearchKey(curKey);
		// Static enum values + real tag values (when fetched for this key), deduped.
		const seen = new Set<string>();
		const vals: string[] = [];
		for (const val of sk?.values ?? []) {
			if (!seen.has(val.toLowerCase())) {
				seen.add(val.toLowerCase());
				vals.push(val);
			}
		}
		if (dynamic.key === curKey) {
			for (const val of dynamic.values) {
				if (!seen.has(val.toLowerCase())) {
					seen.add(val.toLowerCase());
					vals.push(val);
				}
			}
		}
		return vals
			.filter((val) => val.toLowerCase().includes(v))
			.slice(0, 30)
			.map((val) => ({
				kind: "value",
				token: `${curKey}:${val}`,
				key: curKey,
				value: val,
			}));
	}, [bare, colon, curKey, valPrefix, dynamic, tokens, text, projectKeys]);

	useEffect(() => {
		if (!open) return;
		function onDoc(e: MouseEvent) {
			if (ref.current && !ref.current.contains(e.target as Node))
				setOpen(false);
		}
		// Capture phase: accepting a suggestion re-renders the panel synchronously
		// (mousedown is a discrete event → React flushes before the event reaches
		// document), replacing the clicked button. A bubble-phase listener would
		// then see a detached target, think the click was "outside", and close the
		// panel. Capturing runs before that re-render, while the target is still in
		// the tree, so an inside click keeps the panel open (e.g. is: → values).
		document.addEventListener("mousedown", onDoc, true);
		return () => document.removeEventListener("mousedown", onDoc, true);
	}, [open]);

	function commit(raw: string) {
		const t = raw.trim();
		if (t) onChange([...tokens, t]);
		setText("");
		setCaret(0);
		setActive(0);
	}

	// replaceWord swaps the token under the caret with replacement (keeping the
	// negation prefix + the rest of the input), and restores the caret after it.
	function replaceWord(replacement: string) {
		const insert = negChar + replacement;
		const next = text.slice(0, word.start) + insert + text.slice(word.end);
		const pos = word.start + insert.length;
		setText(next);
		setCaret(pos);
		setActive(0);
		setOpen(true);
		requestAnimationFrame(() => {
			const ta = inputRef.current;
			if (ta) {
				ta.focus();
				ta.setSelectionRange(pos, pos);
			}
		});
	}

	function accept(s: Suggestion) {
		if (s.kind === "key") {
			replaceWord(`${s.sk.key}:`);
			return;
		}
		if (s.kind === "text") {
			commit(s.value);
			setOpen(true);
			return;
		}
		// value: commit a chip when the word is the whole input (simple filter),
		// else edit in place within a larger boolean expression.
		if (text.trim() === word.full) {
			commit(negChar + s.token);
			setOpen(true);
		} else {
			replaceWord(`${s.token} `);
		}
	}

	// editChip pulls a committed chip back into the input for editing.
	function editChip(i: number) {
		setText(tokens[i]);
		setCaret(tokens[i].length);
		onChange(tokens.filter((_, j) => j !== i));
		setActive(0);
		setOpen(true);
		inputRef.current?.focus();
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

	// A selected key with no completions (no indexed values yet, or a free-text
	// key) still opens the panel with a hint, so it never looks broken/empty.
	const showHint = open && colon >= 0 && !!curKey && suggestions.length === 0;

	return (
		<div ref={ref} className="relative flex flex-1">
			<div className="flex flex-1 items-center gap-2 rounded-md border border-border bg-card px-2.5 py-1.5 focus-within:ring-2 focus-within:ring-ring/50">
				<Search className="size-4 shrink-0 text-muted-foreground" />
				<div className="flex flex-1 flex-wrap items-center gap-1">
					{tokens.map((tok, i) => (
						<Chip
							// biome-ignore lint/suspicious/noArrayIndexKey: tokens may repeat; position is the identity
							key={`${tok}-${i}`}
							token={tok}
							onEdit={() => editChip(i)}
							onRemove={() => onChange(tokens.filter((_, j) => j !== i))}
						/>
					))}
					<input
						ref={inputRef}
						value={text}
						onChange={(e) => {
							setText(e.target.value);
							setCaret(e.target.selectionStart ?? e.target.value.length);
							setActive(0);
							setOpen(true);
						}}
						onSelect={(e) =>
							setCaret((e.target as HTMLInputElement).selectionStart ?? 0)
						}
						onFocus={() => setOpen(true)}
						onKeyDown={onKey}
						placeholder={tokens.length ? "" : m.query_placeholder()}
						className="min-w-[10ch] flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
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
						className="shrink-0 cursor-pointer text-muted-foreground hover:text-foreground"
					>
						<X className="size-4" />
					</button>
				) : null}
			</div>

			{open && (suggestions.length > 0 || showHint) ? (
				<ul className="absolute top-full left-0 z-30 mt-1 max-h-80 w-full min-w-[18rem] overflow-auto rounded-md border border-border bg-card p-1 shadow-lg">
					{showHint ? (
						<li className="px-2 py-1.5 text-muted-foreground text-xs">
							{m.search_no_values()}
						</li>
					) : null}
					{suggestions.map((s, i) => {
						// Section header before the first key of each group.
						const header =
							s.kind === "key" &&
							(i === 0 ||
								suggestions[i - 1].kind !== "key" ||
								(suggestions[i - 1] as { sk: SearchKey }).sk.group !==
									s.sk.group)
								? GROUP_LABEL[s.sk.group]()
								: null;
						const liKey =
							s.kind === "key"
								? `k:${s.sk.key}`
								: s.kind === "text"
									? "freetext"
									: s.token;
						return (
							<li key={liKey}>
								{header ? (
									<div className="px-2 pt-2 pb-1 font-medium text-[10px] text-muted-foreground uppercase tracking-wide">
										{header}
									</div>
								) : null}
								<button
									type="button"
									// onMouseDown (not onClick) so the input keeps focus through the accept.
									onMouseDown={(e) => {
										e.preventDefault();
										accept(s);
									}}
									onMouseEnter={() => setActive(i)}
									className={cn(
										"flex w-full cursor-pointer items-center justify-between gap-3 rounded-sm px-2 py-1.5 text-left text-sm",
										i === active ? "bg-accent" : "hover:bg-accent/60",
									)}
								>
									{s.kind === "key" ? (
										<>
											<span className="font-mono text-foreground text-xs">
												{s.sk.key}
											</span>
											{KEY_DESC[s.sk.key] ? (
												<span className="ml-3 shrink truncate text-[11px] text-muted-foreground">
													{KEY_DESC[s.sk.key]()}
												</span>
											) : null}
										</>
									) : s.kind === "text" ? (
										<span className="text-foreground text-xs">
											{m.search_freetext({ text: s.value })}
										</span>
									) : (
										<span className="font-mono text-xs">
											<span className="text-muted-foreground">{s.key}:</span>
											<span className="text-primary">{s.value}</span>
										</span>
									)}
								</button>
							</li>
						);
					})}
				</ul>
			) : null}
		</div>
	);
}

function Chip({
	token,
	onEdit,
	onRemove,
}: {
	token: string;
	onEdit: () => void;
	onRemove: () => void;
}) {
	const i = token.indexOf(":");
	const key = i > 0 ? token.slice(0, i) : "";
	const val = i > 0 ? token.slice(i + 1) : token;
	return (
		<span className="inline-flex items-center gap-1 rounded-sm bg-accent px-1.5 py-0.5 font-mono text-xs">
			<button
				type="button"
				onClick={onEdit}
				aria-label={m.query_edit_token()}
				className="inline-flex cursor-pointer items-center gap-1"
			>
				{key ? <span className="text-muted-foreground">{key}:</span> : null}
				<span className="text-primary">{val}</span>
			</button>
			<button
				type="button"
				onClick={onRemove}
				aria-label={m.query_remove_token()}
				className="cursor-pointer text-muted-foreground hover:text-foreground"
			>
				<X className="size-3" />
			</button>
		</span>
	);
}
