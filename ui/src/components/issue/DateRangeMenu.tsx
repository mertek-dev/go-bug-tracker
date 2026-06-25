import { ChevronDown } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { CalendarRange } from "#/components/ui/calendar-range";
import { cn } from "#/lib/cn";
import { RELATIVE_PRESETS, type TimeRange } from "#/lib/timerange";
import { m } from "#/translate/messages.js";

const PRESET_LABEL: Record<string, () => string> = {
	all: () => m.period_all(),
	"1h": () => m.period_1h(),
	"24h": () => m.period_24h(),
	"7d": () => m.period_7d(),
	"14d": () => m.period_14d(),
	"30d": () => m.period_30d(),
	"90d": () => m.period_90d(),
};

function dayFmt(ms: number): string {
	return new Intl.DateTimeFormat(undefined, {
		month: "short",
		day: "numeric",
	}).format(new Date(ms));
}

function rangeLabel(r: TimeRange): string {
	if (r.kind === "absolute") return `${dayFmt(r.start)} – ${dayFmt(r.end)}`;
	const preset = RELATIVE_PRESETS.find((p) => p.minutes === r.minutes);
	return preset ? PRESET_LABEL[preset.key]() : m.period_all();
}

function startOfDay(d: Date): Date {
	return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}
function parseTime(t: string): [number, number] {
	const [h, mm] = t.split(":");
	return [Number(h) || 0, Number(mm) || 0];
}
function combine(day: Date, time: string): number {
	const [h, mm] = parseTime(time);
	return new Date(
		day.getFullYear(),
		day.getMonth(),
		day.getDate(),
		h,
		mm,
	).getTime();
}

export function DateRangeMenu({
	value,
	onChange,
}: {
	value: TimeRange;
	onChange: (r: TimeRange) => void;
}) {
	const [open, setOpen] = useState(false);
	const [custom, setCustom] = useState(false);
	const [start, setStart] = useState<Date | null>(null);
	const [end, setEnd] = useState<Date | null>(null);
	const [startTime, setStartTime] = useState("00:00");
	const [endTime, setEndTime] = useState("23:59");
	const ref = useRef<HTMLDivElement>(null);

	useEffect(() => {
		if (!open) return;
		function onDoc(e: MouseEvent) {
			if (ref.current && !ref.current.contains(e.target as Node))
				setOpen(false);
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
	}, [open]);

	function openCustom() {
		// Seed the calendar from the current range.
		const now = new Date();
		if (value.kind === "absolute") {
			setStart(startOfDay(new Date(value.start)));
			setEnd(startOfDay(new Date(value.end)));
		} else {
			const ms =
				value.minutes > 0 ? value.minutes * 60_000 : 14 * 24 * 60 * 60_000;
			setStart(startOfDay(new Date(now.getTime() - ms)));
			setEnd(startOfDay(now));
		}
		setCustom(true);
	}

	function pick(day: Date) {
		if (!start || (start && end)) {
			setStart(day);
			setEnd(null);
		} else if (day < start) {
			setEnd(start);
			setStart(day);
		} else {
			setEnd(day);
		}
	}

	function applyPreset(minutes: number) {
		onChange({ kind: "period", minutes });
		setCustom(false);
		setOpen(false);
	}

	function applyCustom() {
		if (!start) return;
		const e = end ?? start;
		onChange({
			kind: "absolute",
			start: combine(start, startTime),
			end: combine(e, endTime),
		});
		setCustom(false);
		setOpen(false);
	}

	const activeMinutes = value.kind === "period" ? value.minutes : -1;

	return (
		<div ref={ref} className="relative">
			<button
				type="button"
				onClick={() => setOpen((v) => !v)}
				className="inline-flex max-w-[14rem] cursor-pointer items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 py-1.5 font-medium text-fg text-sm hover:border-accent/50"
			>
				<span className="truncate">{rangeLabel(value)}</span>
				<ChevronDown className="size-3.5 shrink-0 text-muted" />
			</button>

			{open ? (
				<div className="absolute left-0 z-30 mt-1 rounded-md border border-border bg-surface p-1 shadow-lg">
					{!custom ? (
						<div className="w-48">
							{RELATIVE_PRESETS.map((p) => (
								<button
									type="button"
									key={p.key}
									onClick={() => applyPreset(p.minutes)}
									className={cn(
										"flex w-full cursor-pointer items-center rounded px-2 py-1.5 text-left text-sm hover:bg-elevated",
										p.minutes === activeMinutes ? "text-fg" : "text-muted",
									)}
								>
									{PRESET_LABEL[p.key]()}
								</button>
							))}
							<div className="my-1 border-border border-t" />
							<button
								type="button"
								onClick={openCustom}
								className={cn(
									"flex w-full cursor-pointer items-center rounded px-2 py-1.5 text-left text-sm hover:bg-elevated",
									value.kind === "absolute" ? "text-fg" : "text-muted",
								)}
							>
								{m.period_custom()}
							</button>
						</div>
					) : (
						<div className="p-2">
							<CalendarRange start={start} end={end} onPick={pick} />
							<div className="mt-3 flex items-end gap-3 border-border border-t pt-3">
								<label className="flex flex-col gap-1 text-[11px] text-muted">
									{m.date_range_start()}
									<input
										type="time"
										value={startTime}
										onChange={(e) => setStartTime(e.target.value)}
										className="rounded-md border border-border bg-bg px-2 py-1 text-fg text-sm outline-none focus:ring-2 focus:ring-accent/50"
									/>
								</label>
								<label className="flex flex-col gap-1 text-[11px] text-muted">
									{m.date_range_end()}
									<input
										type="time"
										value={endTime}
										onChange={(e) => setEndTime(e.target.value)}
										className="rounded-md border border-border bg-bg px-2 py-1 text-fg text-sm outline-none focus:ring-2 focus:ring-accent/50"
									/>
								</label>
								<div className="flex flex-1 justify-end gap-2">
									<button
										type="button"
										onClick={() => setCustom(false)}
										className="cursor-pointer rounded-md border border-border px-3 py-1.5 text-muted text-sm hover:text-fg"
									>
										{m.common_back()}
									</button>
									<button
										type="button"
										onClick={applyCustom}
										disabled={!start}
										className="cursor-pointer rounded-md bg-accent px-3 py-1.5 font-medium text-accent-fg text-sm hover:bg-accent/90 disabled:opacity-50"
									>
										{m.date_range_apply()}
									</button>
								</div>
							</div>
						</div>
					)}
				</div>
			) : null}
		</div>
	);
}
