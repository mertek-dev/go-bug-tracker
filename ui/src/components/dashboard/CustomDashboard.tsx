import { GripVertical, Pencil, Plus, Trash2, X } from "lucide-react";
import { useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import {
	api,
	type Dashboard,
	type SavedDashboard,
	type WidgetType,
} from "#/lib/api";
import { cn } from "#/lib/cn";
import { m } from "#/translate/messages.js";
import {
	ALL_WIDGET_TYPES,
	METRICS,
	metricLabel,
	WidgetBody,
	widgetTitle,
	widgetTypeLabel,
} from "./widgets";

interface DraftWidget {
	key: string;
	type: WidgetType;
	title: string;
	width: "half" | "full";
	config: Record<string, unknown>;
}

function toDraft(d: SavedDashboard): DraftWidget[] {
	return d.widgets.map((w) => ({
		key: w.id,
		type: w.type,
		title: w.title,
		width: w.width,
		config: w.config ?? {},
	}));
}

function newWidget(type: WidgetType): DraftWidget {
	const wide =
		type === "event_volume" || type === "crash_free" || type === "projects";
	const config: Record<string, unknown> =
		type === "kpi"
			? { metric: "events" }
			: type === "top_issues" || type === "top_txns"
				? { limit: 5 }
				: {};
	return {
		key: crypto.randomUUID(),
		type,
		title: "",
		width: wide ? "full" : "half",
		config,
	};
}

// CustomDashboard renders one saved dashboard. View mode lays its widgets out in
// a responsive grid; edit mode adds rename, add/remove, drag-reorder, and a
// width toggle, persisting the whole layout in one PATCH on Save.
export function CustomDashboard({
	dashboard,
	data,
	isGlobal,
	onChanged,
	onDeleted,
}: {
	dashboard: SavedDashboard;
	data: Dashboard;
	isGlobal: boolean;
	onChanged: () => void;
	onDeleted: () => void;
}) {
	const [editing, setEditing] = useState(false);
	const [name, setName] = useState(dashboard.name);
	const [widgets, setWidgets] = useState<DraftWidget[]>(() =>
		toDraft(dashboard),
	);
	const [drag, setDrag] = useState<number | null>(null);
	const [saving, setSaving] = useState(false);
	const [error, setError] = useState("");

	const addable = ALL_WIDGET_TYPES.filter((t) => isGlobal || t !== "projects");

	function enterEdit() {
		setName(dashboard.name);
		setWidgets(toDraft(dashboard));
		setError("");
		setEditing(true);
	}

	function patchWidget(i: number, patch: Partial<DraftWidget>) {
		setWidgets((ws) => ws.map((w, j) => (j === i ? { ...w, ...patch } : w)));
	}

	function setMetric(i: number, metric: string) {
		setWidgets((ws) =>
			ws.map((w, j) =>
				j === i ? { ...w, config: { ...w.config, metric } } : w,
			),
		);
	}

	function reorder(from: number, to: number) {
		if (from === to) return;
		setWidgets((ws) => {
			const next = [...ws];
			const [moved] = next.splice(from, 1);
			next.splice(to, 0, moved);
			return next;
		});
	}

	async function save() {
		setSaving(true);
		setError("");
		try {
			await api.updateDashboard(dashboard.id, {
				name,
				widgets: widgets.map((w) => ({
					type: w.type,
					title: w.title,
					width: w.width,
					config: w.config,
				})),
			});
			setEditing(false);
			onChanged();
		} catch {
			setError(m.common_error_network());
		} finally {
			setSaving(false);
		}
	}

	async function remove() {
		if (!window.confirm(m.dashboard_delete_confirm())) return;
		setSaving(true);
		try {
			await api.deleteDashboard(dashboard.id);
			onDeleted();
		} catch {
			setError(m.common_error_network());
			setSaving(false);
		}
	}

	const list = editing ? widgets : toDraft(dashboard);

	return (
		<div>
			<div className="mb-3 flex items-center gap-2">
				{editing ? (
					<>
						<Input
							value={name}
							onChange={(e) => setName(e.target.value)}
							placeholder={m.dashboard_rename_placeholder()}
							className="h-8 max-w-xs"
						/>
						<DropdownMenu>
							<DropdownMenuTrigger asChild>
								<Button variant="secondary" size="sm">
									<Plus className="size-4" />
									{m.dashboard_add_widget()}
								</Button>
							</DropdownMenuTrigger>
							<DropdownMenuContent>
								{addable.map((t) => (
									<DropdownMenuItem
										key={t}
										onSelect={() => setWidgets((ws) => [...ws, newWidget(t)])}
									>
										{widgetTypeLabel(t)}
									</DropdownMenuItem>
								))}
							</DropdownMenuContent>
						</DropdownMenu>
						<div className="flex-1" />
						{error ? <span className="text-error text-xs">{error}</span> : null}
						<Button
							variant="ghost"
							size="sm"
							onClick={remove}
							disabled={saving}
							className="text-error hover:text-error"
						>
							<Trash2 className="size-4" />
							{m.dashboard_delete()}
						</Button>
						<Button
							variant="secondary"
							size="sm"
							onClick={() => setEditing(false)}
							disabled={saving}
						>
							{m.common_cancel()}
						</Button>
						<Button size="sm" onClick={save} disabled={saving}>
							{m.common_save()}
						</Button>
					</>
				) : (
					<>
						<div className="flex-1" />
						<Button variant="ghost" size="sm" onClick={enterEdit}>
							<Pencil className="size-4" />
							{m.common_edit()}
						</Button>
					</>
				)}
			</div>

			{list.length === 0 ? (
				<div className="grid place-items-center rounded-xl border border-border border-dashed bg-card px-6 py-16 text-center text-muted-foreground text-sm">
					{m.dashboard_empty_widgets()}
				</div>
			) : (
				<div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
					{list.map((w, i) => (
						<Card
							key={w.key}
							draggable={editing}
							onDragStart={() => editing && setDrag(i)}
							onDragOver={(e) => {
								if (!editing || drag === null) return;
								e.preventDefault();
								if (drag !== i) {
									reorder(drag, i);
									setDrag(i);
								}
							}}
							onDragEnd={() => setDrag(null)}
							data-widget={w.type}
							className={cn(
								"p-4",
								w.width === "full" && "lg:col-span-2",
								editing && "cursor-move ring-1 ring-border",
								drag === i && "opacity-50",
							)}
						>
							{editing ? (
								<div className="mb-3 flex items-center gap-1.5">
									<GripVertical className="size-4 shrink-0 text-muted-foreground" />
									<Input
										value={w.title}
										onChange={(e) => patchWidget(i, { title: e.target.value })}
										placeholder={widgetTitle(w.type, w.config, "")}
										className="h-7 flex-1 text-xs"
									/>
									{w.type === "kpi" ? (
										<Select
											value={(w.config.metric as string) ?? "events"}
											onChange={(e) => setMetric(i, e.target.value)}
											className="h-7 w-auto text-xs"
										>
											{METRICS.map((mt) => (
												<option key={mt} value={mt}>
													{metricLabel(mt)}
												</option>
											))}
										</Select>
									) : null}
									<div className="flex overflow-hidden rounded-md border border-border">
										<WidthBtn
											active={w.width === "half"}
											onClick={() => patchWidget(i, { width: "half" })}
										>
											{m.dashboard_width_half()}
										</WidthBtn>
										<WidthBtn
											active={w.width === "full"}
											onClick={() => patchWidget(i, { width: "full" })}
										>
											{m.dashboard_width_full()}
										</WidthBtn>
									</div>
									<button
										type="button"
										aria-label={m.dashboard_remove_widget()}
										onClick={() =>
											setWidgets((ws) => ws.filter((_, j) => j !== i))
										}
										className="cursor-pointer rounded-sm p-1 text-muted-foreground hover:bg-accent hover:text-error"
									>
										<X className="size-4" />
									</button>
								</div>
							) : (
								<h2 className="mb-3 font-medium text-sm">
									{widgetTitle(w.type, w.config, w.title)}
								</h2>
							)}
							<div className={cn(editing && "pointer-events-none")}>
								<WidgetBody type={w.type} config={w.config} data={data} />
							</div>
						</Card>
					))}
				</div>
			)}
		</div>
	);
}

function WidthBtn({
	active,
	onClick,
	children,
}: {
	active: boolean;
	onClick: () => void;
	children: React.ReactNode;
}) {
	return (
		<button
			type="button"
			onClick={onClick}
			className={cn(
				"cursor-pointer px-2 py-1 text-[11px]",
				active
					? "bg-accent text-foreground"
					: "text-muted-foreground hover:bg-accent/50",
			)}
		>
			{children}
		</button>
	);
}
