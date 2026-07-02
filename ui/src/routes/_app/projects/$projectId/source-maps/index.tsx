import { createFileRoute } from "@tanstack/react-router";
import { Download, FileCode2, Trash2, Upload } from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import { PageHeader } from "#/components/PageHeader";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import {
	Dialog,
	DialogClose,
	DialogContent,
	DialogFooter,
	DialogHeader,
	DialogTrigger,
} from "#/components/ui/dialog";
import { Input } from "#/components/ui/input";
import { Label } from "#/components/ui/label";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, type Artifact, type ArtifactRelease, api } from "#/lib/api";
import { cn } from "#/lib/cn";
import { formatBytes } from "#/lib/contextformat";
import { relativeTime } from "#/lib/time";
import { useProject } from "#/lib/useProject";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/source-maps/")({
	component: SourceMapsPage,
});

function SourceMapsPage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const [releases, setReleases] = useState<ArtifactRelease[] | null>(null);
	const [selected, setSelected] = useState<string | null>(null);
	const [error, setError] = useState("");

	function loadReleases(select?: string) {
		return api
			.listArtifactReleases(projectId)
			.then((r) => {
				const list = r ?? [];
				setReleases(list);
				setSelected((cur) => {
					const next = select ?? cur;
					if (next && list.some((x) => x.release === next)) return next;
					return list[0]?.release ?? null;
				});
			})
			.catch((e) =>
				setError(e instanceof ApiError ? e.message : m.common_error_network()),
			);
	}

	// biome-ignore lint/correctness/useExhaustiveDependencies: reload on project change
	useEffect(() => {
		setReleases(null);
		setSelected(null);
		loadReleases();
	}, [projectId]);

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.source_maps_title() },
				]}
			/>

			<div className="mb-4 flex items-start justify-between gap-4">
				<p className="max-w-2xl text-muted-foreground text-sm">
					{m.source_maps_desc()}
				</p>
				<UploadDialog
					projectId={projectId}
					defaultRelease={selected ?? ""}
					onUploaded={(rel) => loadReleases(rel)}
				/>
			</div>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}

			{releases === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : releases.length === 0 ? (
				<Card className="grid place-items-center px-6 py-16 text-center">
					<FileCode2 className="size-8 text-muted-foreground" />
					<h2 className="mt-3 font-medium">{m.source_maps_empty_title()}</h2>
					<p className="mt-1 max-w-md text-muted-foreground text-sm">
						{m.source_maps_empty_desc()}
					</p>
				</Card>
			) : (
				<div className="grid gap-4 md:grid-cols-[minmax(200px,280px)_1fr]">
					<ReleaseList
						releases={releases}
						selected={selected}
						onSelect={setSelected}
					/>
					{selected ? (
						<FilesPanel
							projectId={projectId}
							release={selected}
							onChanged={() => loadReleases(selected)}
						/>
					) : (
						<Card className="grid place-items-center px-6 py-16 text-muted-foreground text-sm">
							{m.source_maps_no_release_selected()}
						</Card>
					)}
				</div>
			)}
		</div>
	);
}

function ReleaseList({
	releases,
	selected,
	onSelect,
}: {
	releases: ArtifactRelease[];
	selected: string | null;
	onSelect: (r: string) => void;
}) {
	return (
		<Card className="h-fit overflow-hidden p-0">
			<div className="border-border border-b px-3 py-2 font-medium text-muted-foreground text-xs uppercase tracking-wide">
				{m.source_maps_releases_heading()}
			</div>
			<ul>
				{releases.map((r) => (
					<li key={r.release}>
						<button
							type="button"
							onClick={() => onSelect(r.release)}
							className={cn(
								"flex w-full cursor-pointer flex-col gap-0.5 border-border border-b px-3 py-2.5 text-left transition-colors last:border-b-0 hover:bg-accent",
								selected === r.release && "bg-accent",
							)}
						>
							<span className="truncate font-medium font-mono text-sm">
								{r.release}
							</span>
							<span className="text-muted-foreground text-xs">
								{m.source_maps_files_count({ count: r.count })} ·{" "}
								{formatBytes(r.total_size)}
							</span>
						</button>
					</li>
				))}
			</ul>
		</Card>
	);
}

function FilesPanel({
	projectId,
	release,
	onChanged,
}: {
	projectId: string;
	release: string;
	onChanged: () => void;
}) {
	const [files, setFiles] = useState<Artifact[] | null>(null);
	const [error, setError] = useState("");
	const [confirmId, setConfirmId] = useState("");
	const [busyId, setBusyId] = useState("");

	useEffect(() => {
		setFiles(null);
		setConfirmId("");
		api
			.listArtifacts(projectId, release)
			.then((f) => setFiles(f ?? []))
			.catch((e) =>
				setError(e instanceof ApiError ? e.message : m.common_error_network()),
			);
	}, [projectId, release]);

	async function del(id: string) {
		setBusyId(id);
		try {
			await api.deleteArtifact(projectId, id);
			setFiles((cur) => (cur ? cur.filter((f) => f.id !== id) : cur));
			onChanged();
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_network());
		} finally {
			setBusyId("");
			setConfirmId("");
		}
	}

	return (
		<Card className="overflow-hidden p-0">
			<div className="flex items-center justify-between gap-2 border-border border-b px-4 py-2.5">
				<span className="min-w-0 truncate font-medium font-mono text-sm">
					{release}
				</span>
				<div className="flex shrink-0 items-center gap-2">
					{files ? (
						<span className="text-muted-foreground text-xs">
							{m.source_maps_files_count({ count: files.length })}
						</span>
					) : null}
					{files && files.length > 0 ? (
						<Button asChild variant="outline" size="sm">
							<a href={api.releaseBundleUrl(projectId, release)}>
								<Download className="size-4" />
								{m.source_maps_download_all()}
							</a>
						</Button>
					) : null}
				</div>
			</div>

			{error ? <p className="px-4 py-2 text-error text-sm">{error}</p> : null}

			{files === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : files.length === 0 ? (
				<p className="px-4 py-10 text-center text-muted-foreground text-sm">
					{m.source_maps_release_empty()}
				</p>
			) : (
				<ul className="divide-y divide-border">
					{files.map((f) => (
						<li key={f.id} className="flex items-center gap-3 px-4 py-2.5">
							<div className="min-w-0 flex-1">
								<div className="truncate font-mono text-sm">{f.name}</div>
								<div className="mt-0.5 flex items-center gap-2 text-muted-foreground text-xs">
									<Badge
										variant={f.type === "sourcemap" ? "secondary" : "outline"}
										className="text-[11px]"
									>
										{f.type === "sourcemap"
											? m.source_maps_type_sourcemap()
											: m.source_maps_type_minified()}
									</Badge>
									<span>{formatBytes(f.size)}</span>
									<span>· {relativeTime(f.created_at)}</span>
								</div>
							</div>
							{confirmId === f.id ? (
								<div className="flex shrink-0 items-center gap-1">
									<Button
										variant="destructive"
										size="sm"
										disabled={busyId === f.id}
										onClick={() => del(f.id)}
									>
										{m.source_maps_confirm_delete()}
									</Button>
									<Button
										variant="ghost"
										size="sm"
										onClick={() => setConfirmId("")}
									>
										{m.common_cancel()}
									</Button>
								</div>
							) : (
								<div className="flex shrink-0 items-center gap-1">
									<Button
										asChild
										variant="ghost"
										size="icon-sm"
										aria-label={m.source_maps_download()}
										className="text-muted-foreground hover:text-foreground"
									>
										<a href={api.artifactDownloadUrl(projectId, f.id)}>
											<Download className="size-4" />
										</a>
									</Button>
									<Button
										variant="ghost"
										size="icon-sm"
										aria-label={m.source_maps_delete()}
										className="text-muted-foreground hover:text-destructive"
										onClick={() => setConfirmId(f.id)}
									>
										<Trash2 className="size-4" />
									</Button>
								</div>
							)}
						</li>
					))}
				</ul>
			)}
		</Card>
	);
}

type PendingType = "minified" | "sourcemap" | "zip";
type Pending = { file: File; name: string; type: PendingType };

function detectType(name: string): PendingType {
	if (/\.zip$/i.test(name)) return "zip";
	return /\.map$/i.test(name) ? "sourcemap" : "minified";
}

function typeLabel(t: PendingType): string {
	if (t === "zip") return m.source_maps_type_zip();
	return t === "sourcemap"
		? m.source_maps_type_sourcemap()
		: m.source_maps_type_minified();
}

function fileToBase64(file: File): Promise<string> {
	return new Promise((resolve, reject) => {
		const r = new FileReader();
		r.onerror = () => reject(r.error);
		r.onload = () => resolve(String(r.result).split(",")[1] ?? "");
		r.readAsDataURL(file);
	});
}

function UploadDialog({
	projectId,
	defaultRelease,
	onUploaded,
}: {
	projectId: string;
	defaultRelease: string;
	onUploaded: (release: string) => void;
}) {
	const [open, setOpen] = useState(false);
	const [release, setRelease] = useState(defaultRelease);
	const [pending, setPending] = useState<Pending[]>([]);
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");

	function reset() {
		setRelease(defaultRelease);
		setPending([]);
		setError("");
	}

	function onPick(list: FileList | null) {
		if (!list) return;
		setPending(
			Array.from(list).map((file) => ({
				file,
				name: file.name,
				type: detectType(file.name),
			})),
		);
	}

	async function submit(e: FormEvent) {
		e.preventDefault();
		if (!release.trim() || pending.length === 0) return;
		setBusy(true);
		setError("");
		try {
			const rel = release.trim();
			for (const p of pending) {
				const content_base64 = await fileToBase64(p.file);
				if (p.type === "zip") {
					// A zip is extracted server-side into its constituent artifacts.
					await api.uploadArtifactBundle(projectId, {
						release: rel,
						content_base64,
					});
				} else {
					await api.uploadArtifact(projectId, {
						release: rel,
						name: p.name.trim() || p.file.name,
						type: p.type,
						content_base64,
					});
				}
			}
			onUploaded(rel);
			reset();
			setOpen(false);
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_network(),
			);
		} finally {
			setBusy(false);
		}
	}

	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				setOpen(o);
				if (o) setRelease(defaultRelease);
				else reset();
			}}
		>
			<DialogTrigger asChild>
				<Button size="sm" className="shrink-0">
					<Upload className="size-4" />
					{m.source_maps_upload()}
				</Button>
			</DialogTrigger>
			<DialogContent className="max-w-lg">
				<DialogHeader
					title={m.source_maps_upload_title()}
					description={m.source_maps_upload_desc()}
				/>
				<form onSubmit={submit}>
					<div className="flex flex-col gap-1.5">
						<Label htmlFor="sm-release">{m.source_maps_release_label()}</Label>
						<Input
							id="sm-release"
							placeholder={m.source_maps_release_placeholder()}
							value={release}
							onChange={(e) => setRelease(e.target.value)}
						/>
					</div>

					<div className="mt-4 flex flex-col gap-1.5">
						<Label htmlFor="sm-files">{m.source_maps_files_label()}</Label>
						<Input
							id="sm-files"
							type="file"
							multiple
							accept=".js,.mjs,.cjs,.map,.jsbundle,.zip,application/zip"
							className="cursor-pointer file:mr-3 file:cursor-pointer file:rounded file:border-0 file:bg-accent file:px-2 file:py-0.5 file:text-foreground file:text-xs"
							onChange={(e) => onPick(e.target.files)}
						/>
					</div>

					{pending.length > 0 ? (
						<ul className="mt-3 max-h-56 divide-y divide-border overflow-y-auto rounded-md border border-border">
							{pending.map((p, i) => (
								<li
									key={p.file.name}
									className="flex items-center gap-2 px-3 py-2"
								>
									<div className="min-w-0 flex-1">
										<div className="truncate font-mono text-foreground text-xs">
											{p.name}
										</div>
										<div className="text-muted-foreground text-xs">
											{formatBytes(p.file.size)}
										</div>
									</div>
									<Badge
										variant={p.type === "minified" ? "outline" : "secondary"}
										className="shrink-0 text-[11px]"
									>
										{typeLabel(p.type)}
									</Badge>
									<Button
										type="button"
										variant="ghost"
										size="icon-sm"
										aria-label={m.source_maps_remove()}
										className="shrink-0 text-muted-foreground hover:text-destructive"
										onClick={() =>
											setPending((cur) => cur.filter((_, j) => j !== i))
										}
									>
										<Trash2 className="size-4" />
									</Button>
								</li>
							))}
						</ul>
					) : null}

					{error ? <p className="mt-3 text-error text-sm">{error}</p> : null}

					<DialogFooter>
						<DialogClose asChild>
							<Button type="button" variant="ghost" size="sm">
								{m.common_cancel()}
							</Button>
						</DialogClose>
						<Button
							type="submit"
							size="sm"
							disabled={busy || !release.trim() || pending.length === 0}
						>
							{busy ? m.source_maps_uploading() : m.source_maps_upload()}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}
