import GB from "country-flag-icons/react/3x2/GB";
import VN from "country-flag-icons/react/3x2/VN";
import { Check, ChevronDown } from "lucide-react";
import type { ComponentType } from "react";
import { useEffect, useRef, useState } from "react";
import { getLocale, locales, setLocale } from "#/translate/runtime.js";

type FlagComponent = ComponentType<{ className?: string; title?: string }>;

// Map each locale to its display name + flag. Add a line here per new language.
const LOCALES: Record<string, { name: string; Flag: FlagComponent }> = {
	en: { name: "English", Flag: GB },
	vi: { name: "Tiếng Việt", Flag: VN },
};

const FLAG_CLASS = "h-4 w-6 shrink-0 rounded-sm";

/** Language picker: a flag + name dropdown. setLocale persists (cookie) + reloads. */
export function LanguageDropdown() {
	const current = getLocale();
	const [open, setOpen] = useState(false);
	const ref = useRef<HTMLDivElement>(null);

	useEffect(() => {
		function onDoc(e: MouseEvent) {
			if (ref.current && !ref.current.contains(e.target as Node)) {
				setOpen(false);
			}
		}
		function onKey(e: KeyboardEvent) {
			if (e.key === "Escape") setOpen(false);
		}
		document.addEventListener("mousedown", onDoc);
		document.addEventListener("keydown", onKey);
		return () => {
			document.removeEventListener("mousedown", onDoc);
			document.removeEventListener("keydown", onKey);
		};
	}, []);

	const cur = LOCALES[current] ?? {
		name: current,
		Flag: (() => null) as FlagComponent,
	};
	const CurFlag = cur.Flag;

	return (
		<div ref={ref} className="relative inline-block">
			<button
				type="button"
				aria-haspopup="listbox"
				aria-expanded={open}
				onClick={() => setOpen((o) => !o)}
				className="flex h-9 w-56 cursor-pointer items-center justify-between gap-2 rounded-md border border-border bg-bg px-3 text-sm text-fg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60"
			>
				<span className="flex items-center gap-2 truncate">
					<CurFlag className={FLAG_CLASS} />
					{cur.name}
				</span>
				<ChevronDown className="size-4 shrink-0 text-muted" />
			</button>

			{open ? (
				<ul
					// biome-ignore lint/a11y/useSemanticElements: lightweight listbox built on a ul
					role="listbox"
					className="absolute z-20 mt-1 w-56 overflow-hidden rounded-md border border-border bg-surface p-1 shadow-lg"
				>
					{locales.map((l) => {
						const it = LOCALES[l] ?? {
							name: l,
							Flag: (() => null) as FlagComponent,
						};
						const Flag = it.Flag;
						const selected = l === current;
						return (
							<li key={l}>
								<button
									type="button"
									// biome-ignore lint/a11y/useSemanticElements: option inside the ul listbox
									role="option"
									aria-selected={selected}
									onClick={() => (selected ? setOpen(false) : setLocale(l))}
									className="flex w-full cursor-pointer items-center gap-2 rounded px-2 py-1.5 text-left text-fg text-sm hover:bg-elevated"
								>
									<Flag className={FLAG_CLASS} />
									<span className="flex-1 truncate">{it.name}</span>
									{selected ? (
										<Check className="size-4 shrink-0 text-accent" />
									) : null}
								</button>
							</li>
						);
					})}
				</ul>
			) : null}
		</div>
	);
}
