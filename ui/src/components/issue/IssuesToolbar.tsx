import { useNavigate } from "@tanstack/react-router";
import { ChevronDown, Trash2 } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { DateRangeMenu } from "#/components/issue/DateRangeMenu";
import { PlatformBadge } from "#/components/issue/PlatformBadge";
import { QueryInput } from "#/components/issue/QueryInput";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { Input } from "#/components/ui/input";
import type { Project, SavedSearch } from "#/lib/api";
import { cn } from "#/lib/cn";
import type { TimeRange } from "#/lib/timerange";
import { m } from "#/translate/messages.js";

const SORTS = [
	{ value: "last_seen", label: () => m.sort_last_seen() },
	{ value: "first_seen", label: () => m.sort_age() },
	{ value: "trend", label: () => m.sort_trends() },
	{ value: "events", label: () => m.sort_events() },
	{ value: "users", label: () => m.sort_users() },
	{ value: "priority", label: () => m.sort_priority() },
];

const PRIORITIES = [
	{ value: "high", label: () => m.priority_high() },
	{ value: "medium", label: () => m.priority_medium() },
	{ value: "low", label: () => m.priority_low() },
];

export interface ToolbarState {
	tokens: string[];
	environment: string;
	priority: string;
	timeRange: TimeRange;
	sort: string;
}

export function IssuesToolbar({
	projectId,
	projects,
	project,
	environments,
	state,
	onChange,
	savedSearches,
	onSave,
	onApply,
	onDelete,
}: {
	projectId: string;
	projects: Project[];
	project: Project | null;
	environments: string[];
	state: ToolbarState;
	onChange: (next: Partial<ToolbarState>) => void;
	savedSearches: SavedSearch[];
	onSave: (name: string) => void;
	onApply: (s: SavedSearch) => void;
	onDelete: (id: string) => void;
}) {
	const navigate = useNavigate();
	const sortLabel =
		SORTS.find((s) => s.value === state.sort)?.label() ?? m.sort_last_seen();

	return (
		<div className="mb-4 flex flex-wrap items-center gap-2">
			{/* Project selector */}
			<Menu
				trigger={
					<Trigger
						icon={
							project?.platform ? (
								<PlatformBadge platform={project.platform} size={16} />
							) : undefined
						}
						label={project?.name ?? projectId}
					/>
				}
			>
				<DropdownMenuLabel>{m.toolbar_project()}</DropdownMenuLabel>
				{projects.map((p) => (
					<DropdownMenuItem
						key={p.id}
						onSelect={() =>
							navigate({
								to: "/projects/$projectId",
								params: { projectId: p.id },
							})
						}
						className={
							p.id === projectId ? "text-foreground" : "text-muted-foreground"
						}
					>
						<span className="flex w-4 justify-center">
							<PlatformBadge platform={p.platform} size={16} />
						</span>
						{p.name}
					</DropdownMenuItem>
				))}
			</Menu>

			{/* Environment */}
			<Menu trigger={<Trigger label={state.environment || m.env_all()} />}>
				<DropdownMenuItem onSelect={() => onChange({ environment: "" })}>
					{m.env_all()}
				</DropdownMenuItem>
				{environments.map((e) => (
					<DropdownMenuItem
						key={e}
						onSelect={() => onChange({ environment: e })}
					>
						{e}
					</DropdownMenuItem>
				))}
			</Menu>

			{/* Priority */}
			<Menu
				trigger={
					<Trigger
						label={
							PRIORITIES.find((p) => p.value === state.priority)?.label() ??
							m.priority_all()
						}
					/>
				}
			>
				<DropdownMenuItem onSelect={() => onChange({ priority: "" })}>
					{m.priority_all()}
				</DropdownMenuItem>
				{PRIORITIES.map((p) => (
					<DropdownMenuItem
						key={p.value}
						onSelect={() => onChange({ priority: p.value })}
						className={
							p.value === state.priority
								? "text-foreground"
								: "text-muted-foreground"
						}
					>
						{p.label()}
					</DropdownMenuItem>
				))}
			</Menu>

			{/* Date range */}
			<DateRangeMenu
				value={state.timeRange}
				onChange={(timeRange) => onChange({ timeRange })}
			/>

			{/* Query builder */}
			<QueryInput
				tokens={state.tokens}
				onChange={(tokens) => onChange({ tokens })}
				projectId={projectId}
			/>

			{/* Sort */}
			<Menu align="end" trigger={<Trigger label={sortLabel} />}>
				<DropdownMenuLabel>{m.sort_by()}</DropdownMenuLabel>
				{SORTS.map((s) => (
					<DropdownMenuItem
						key={s.value}
						onSelect={() => onChange({ sort: s.value })}
						className={
							s.value === state.sort
								? "text-foreground"
								: "text-muted-foreground"
						}
					>
						{s.label()}
					</DropdownMenuItem>
				))}
			</Menu>

			<SaveAs
				savedSearches={savedSearches}
				onSave={onSave}
				onApply={onApply}
				onDelete={onDelete}
			/>
		</div>
	);
}

function Trigger({ icon, label }: { icon?: ReactNode; label: string }) {
	return (
		<span className="inline-flex max-w-[12rem] cursor-pointer items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1.5 font-medium text-foreground text-sm hover:border-primary/50">
			{icon ? <span className="text-muted-foreground">{icon}</span> : null}
			<span className="truncate">{label}</span>
			<ChevronDown className="size-3.5 shrink-0 text-muted-foreground" />
		</span>
	);
}

function Menu({
	trigger,
	children,
	align = "start",
}: {
	trigger: ReactNode;
	children: ReactNode;
	align?: "start" | "end";
}) {
	return (
		<DropdownMenu>
			<DropdownMenuTrigger className="outline-none">
				{trigger}
			</DropdownMenuTrigger>
			<DropdownMenuContent align={align} className="max-h-72 overflow-auto">
				{children}
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

// Save-as: a custom popover (so it can host a text input) with a name field +
// the list of saved searches (apply by click, delete by trash).
function SaveAs({
	savedSearches,
	onSave,
	onApply,
	onDelete,
}: {
	savedSearches: SavedSearch[];
	onSave: (name: string) => void;
	onApply: (s: SavedSearch) => void;
	onDelete: (id: string) => void;
}) {
	const [open, setOpen] = useState(false);
	const [name, setName] = useState("");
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

	function save() {
		if (!name.trim()) return;
		onSave(name.trim());
		setName("");
		setOpen(false);
	}

	return (
		<div ref={ref} className="relative">
			<button
				type="button"
				onClick={() => setOpen((v) => !v)}
				className="inline-flex cursor-pointer items-center gap-1.5 rounded-md bg-primary px-3 py-1.5 font-medium text-primary-foreground text-sm hover:bg-primary/90"
			>
				{m.toolbar_save_as()}
			</button>
			{open ? (
				<div className="absolute right-0 z-30 mt-1 w-64 rounded-md border border-border bg-card p-2 shadow-lg">
					<div className="flex gap-1.5">
						<Input
							value={name}
							onChange={(e) => setName(e.target.value)}
							onKeyDown={(e) => e.key === "Enter" && save()}
							placeholder={m.saved_name_placeholder()}
							autoFocus
							className="h-8 min-w-0 flex-1"
						/>
						<button
							type="button"
							onClick={save}
							disabled={!name.trim()}
							className="cursor-pointer rounded-md bg-primary px-2.5 py-1 font-medium text-primary-foreground text-sm hover:bg-primary/90 disabled:opacity-50"
						>
							{m.saved_save()}
						</button>
					</div>
					{savedSearches.length > 0 ? (
						<ul className="mt-2 max-h-56 overflow-auto border-border border-t pt-1">
							{savedSearches.map((s) => (
								<li
									key={s.id}
									className="group flex items-center gap-2 rounded px-2 py-1.5 text-sm hover:bg-accent"
								>
									<button
										type="button"
										onClick={() => {
											onApply(s);
											setOpen(false);
										}}
										className="min-w-0 flex-1 cursor-pointer truncate text-left text-foreground"
									>
										{s.name}
									</button>
									<button
										type="button"
										aria-label={m.saved_delete()}
										onClick={() => onDelete(s.id)}
										className={cn(
											"shrink-0 cursor-pointer text-muted-foreground opacity-0 hover:text-error group-hover:opacity-100",
										)}
									>
										<Trash2 className="size-3.5" />
									</button>
								</li>
							))}
						</ul>
					) : null}
				</div>
			) : null}
		</div>
	);
}
