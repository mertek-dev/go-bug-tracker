import { ChevronLeft, ChevronRight } from "lucide-react";
import { useState } from "react";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";

// A dependency-free two-month range calendar. Emits the clicked day (midnight,
// local) via onPick; the parent owns the two-click start/end selection logic.
// Month and weekday labels come from Intl, so they localize without message
// keys.

function startOfDay(d: Date): Date {
	return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}
function startOfMonth(d: Date): Date {
	return new Date(d.getFullYear(), d.getMonth(), 1);
}
function addMonths(d: Date, n: number): Date {
	return new Date(d.getFullYear(), d.getMonth() + n, 1);
}
function sameDay(a: Date | null, b: Date | null): boolean {
	return (
		!!a &&
		!!b &&
		a.getFullYear() === b.getFullYear() &&
		a.getMonth() === b.getMonth() &&
		a.getDate() === b.getDate()
	);
}

const WEEKDAYS = (() => {
	const fmt = new Intl.DateTimeFormat(undefined, { weekday: "narrow" });
	// 2023-01-01 is a Sunday — build a Sun-first header row.
	return Array.from({ length: 7 }, (_, i) =>
		fmt.format(new Date(2023, 0, 1 + i)),
	);
})();

function monthGrid(month: Date): Date[] {
	const first = startOfMonth(month);
	const lead = first.getDay(); // 0 = Sunday
	const start = new Date(first.getFullYear(), first.getMonth(), 1 - lead);
	return Array.from({ length: 42 }, (_, i) =>
		startOfDay(
			new Date(start.getFullYear(), start.getMonth(), start.getDate() + i),
		),
	);
}

function Month({
	month,
	start,
	end,
	today,
	onPick,
}: {
	month: Date;
	start: Date | null;
	end: Date | null;
	today: Date;
	onPick: (d: Date) => void;
}) {
	const title = new Intl.DateTimeFormat(undefined, {
		month: "long",
		year: "numeric",
	}).format(month);
	const days = monthGrid(month);
	const lo = start && end && start > end ? end : start;
	const hi = start && end && start > end ? start : end;
	return (
		<div className="w-56">
			<div className="mb-2 text-center font-medium text-foreground text-sm">
				{title}
			</div>
			<div className="grid grid-cols-7 gap-y-1">
				{WEEKDAYS.map((w, i) => (
					<div
						// biome-ignore lint/suspicious/noArrayIndexKey: fixed 7-day header, position is identity
						key={i}
						className="text-center text-[10px] text-muted-foreground"
					>
						{w}
					</div>
				))}
				{days.map((d) => {
					const inMonth = d.getMonth() === month.getMonth();
					const isStart = sameDay(d, start);
					const isEnd = sameDay(d, end);
					const inRange = lo && hi && d >= lo && d <= hi;
					const isToday = sameDay(d, today);
					return (
						<button
							type="button"
							key={d.getTime()}
							onClick={() => onPick(d)}
							className={cn(
								"mx-auto flex size-7 items-center justify-center rounded-md text-xs",
								!inMonth && "text-muted-foreground/40",
								inMonth && "text-foreground hover:bg-accent",
								inRange &&
									!isStart &&
									!isEnd &&
									"rounded-none bg-primary/10/40",
								(isStart || isEnd) &&
									"bg-primary text-primary-foreground hover:bg-primary",
								isToday && !isStart && !isEnd && "ring-1 ring-ring/50",
							)}
						>
							{d.getDate()}
						</button>
					);
				})}
			</div>
		</div>
	);
}

export function CalendarRange({
	start,
	end,
	onPick,
}: {
	start: Date | null;
	end: Date | null;
	onPick: (d: Date) => void;
}) {
	const today = startOfDay(new Date());
	// Show two months ending on the current month; nav shifts the pair.
	const [left, setLeft] = useState<Date>(() =>
		addMonths(startOfMonth(end ?? today), -1),
	);
	return (
		<div>
			<div className="mb-1 flex items-center justify-between px-1">
				<button
					type="button"
					aria-label={m.calendar_prev_month()}
					onClick={() => setLeft((d) => addMonths(d, -1))}
					className="cursor-pointer rounded-sm p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
				>
					<ChevronLeft className="size-4" />
				</button>
				<button
					type="button"
					aria-label={m.calendar_next_month()}
					onClick={() => setLeft((d) => addMonths(d, 1))}
					className="cursor-pointer rounded-sm p-1 text-muted-foreground hover:bg-accent hover:text-foreground"
				>
					<ChevronRight className="size-4" />
				</button>
			</div>
			<div className="flex gap-4">
				<Month
					month={left}
					start={start}
					end={end}
					today={today}
					onPick={onPick}
				/>
				<Month
					month={addMonths(left, 1)}
					start={start}
					end={end}
					today={today}
					onPick={onPick}
				/>
			</div>
		</div>
	);
}
