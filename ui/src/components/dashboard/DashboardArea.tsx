import { ChevronDown, LayoutGrid, Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { CustomDashboard } from "#/components/dashboard/CustomDashboard";
import { DashboardView } from "#/components/dashboard/DashboardView";
import { DateRangeMenu } from "#/components/issue/DateRangeMenu";
import { PageHeader } from "#/components/PageHeader";
import { Button } from "#/components/ui/button";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "#/components/ui/dropdown-menu";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Dashboard, type SavedDashboard } from "#/lib/api";
import { DEFAULT_RANGE, type TimeRange, toRangeParams } from "#/lib/timerange";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

const OVERVIEW = "overview";

// DashboardArea powers both the project Overview (`projectId` set) and the
// global Dashboard. It fetches one windowed Overview payload that every widget
// renders from, lists the scope's saved dashboards, and lets the user switch
// between the built-in Overview and editable custom dashboards.
export function DashboardArea({ projectId }: { projectId?: string }) {
	const isGlobal = !projectId;
	const project = useProject(projectId);
	const [range, setRange] = useState<TimeRange>(DEFAULT_RANGE);
	const [data, setData] = useState<Dashboard | null>(null);
	const [error, setError] = useState("");
	const [list, setList] = useState<SavedDashboard[]>([]);
	const [selected, setSelected] = useState<string>(OVERVIEW);
	const [cfg, setCfg] = useState<SavedDashboard | null>(null);

	// The shared Overview aggregation for the window.
	useEffect(() => {
		let active = true;
		setData(null);
		setError("");
		const p = toRangeParams(range);
		(isGlobal ? api.getGlobalDashboard(p) : api.getDashboard(projectId, p))
			.then((d) => active && setData(d))
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		return () => {
			active = false;
		};
	}, [projectId, isGlobal, range]);

	const loadList = useCallback(() => {
		(isGlobal
			? api.listGlobalDashboards()
			: api.listProjectDashboards(projectId)
		)
			.then((ds) => setList(ds ?? []))
			.catch(() => setList([]));
	}, [projectId, isGlobal]);

	useEffect(() => {
		loadList();
	}, [loadList]);

	// Load the selected custom dashboard's config (widgets).
	useEffect(() => {
		if (selected === OVERVIEW) {
			setCfg(null);
			return;
		}
		let active = true;
		setCfg(null);
		api
			.getSavedDashboard(selected)
			.then((d) => active && setCfg(d))
			.catch(() => active && setSelected(OVERVIEW));
		return () => {
			active = false;
		};
	}, [selected]);

	async function createDashboard() {
		try {
			const d = isGlobal
				? await api.createGlobalDashboard(m.dashboard_default_name())
				: await api.createProjectDashboard(
						projectId,
						m.dashboard_default_name(),
					);
			loadList();
			setCfg(d);
			setSelected(d.id);
		} catch {
			setError(m.common_error_network());
		}
	}

	const builtinLabel = isGlobal ? m.dashboard_title() : m.nav_overview();
	const currentLabel =
		selected === OVERVIEW ? builtinLabel : (cfg?.name ?? builtinLabel);

	const crumbs = isGlobal
		? [{ label: currentLabel }]
		: [
				{ label: m.nav_projects(), to: "/projects" as const },
				{
					label: project?.name ?? projectId,
					to: "/projects/$projectId" as const,
					params: { projectId },
				},
				{ label: currentLabel },
			];

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				docTitle={currentLabel}
				docContext={project?.name}
				crumbs={crumbs}
				actions={
					<>
						<DropdownMenu>
							<DropdownMenuTrigger asChild>
								<Button variant="secondary" size="sm">
									<LayoutGrid className="size-4" />
									{currentLabel}
									<ChevronDown className="size-4" />
								</Button>
							</DropdownMenuTrigger>
							<DropdownMenuContent className="min-w-[200px]">
								<DropdownMenuItem onSelect={() => setSelected(OVERVIEW)}>
									{builtinLabel}
								</DropdownMenuItem>
								{list.length > 0 ? <DropdownMenuSeparator /> : null}
								{list.map((d) => (
									<DropdownMenuItem
										key={d.id}
										onSelect={() => setSelected(d.id)}
									>
										{d.name}
									</DropdownMenuItem>
								))}
								<DropdownMenuSeparator />
								<DropdownMenuItem onSelect={createDashboard}>
									<Plus className="size-4" />
									{m.dashboard_new()}
								</DropdownMenuItem>
							</DropdownMenuContent>
						</DropdownMenu>
						<DateRangeMenu value={range} onChange={setRange} />
					</>
				}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{data === null && !error ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : data ? (
				selected === OVERVIEW ? (
					<DashboardView data={data} />
				) : cfg ? (
					<CustomDashboard
						key={cfg.id}
						dashboard={cfg}
						data={data}
						isGlobal={isGlobal}
						onChanged={() => {
							loadList();
							api
								.getSavedDashboard(cfg.id)
								.then(setCfg)
								.catch(() => {});
						}}
						onDeleted={() => {
							setSelected(OVERVIEW);
							loadList();
						}}
					/>
				) : (
					<div className="grid place-items-center py-16">
						<Spinner />
					</div>
				)
			) : null}
		</div>
	);
}
