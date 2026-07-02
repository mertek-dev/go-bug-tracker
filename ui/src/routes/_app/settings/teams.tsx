import { createFileRoute } from "@tanstack/react-router";
import { Plus } from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Checkbox } from "#/components/ui/checkbox";
import {
	Dialog,
	DialogClose,
	DialogContent,
	DialogFooter,
	DialogHeader,
	DialogTrigger,
} from "#/components/ui/dialog";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Team, type User } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/teams")({
	component: TeamsPage,
});

function TeamsPage() {
	const [teams, setTeams] = useState<Team[] | null>(null);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState("");
	const [editing, setEditing] = useState<string | null>(null);
	const [editName, setEditName] = useState("");
	// Member management: which team's roster is open, the selected user ids, and
	// the org users to choose from.
	const [users, setUsers] = useState<User[]>([]);
	const [memberTeam, setMemberTeam] = useState<string | null>(null);
	const [memberSel, setMemberSel] = useState<string[]>([]);
	const [memberBusy, setMemberBusy] = useState(false);

	async function reload() {
		setTeams((await api.listTeams()) ?? []);
	}

	// biome-ignore lint/correctness/useExhaustiveDependencies: reload is stable; load once on mount
	useEffect(() => {
		reload().catch((e) =>
			setError(e instanceof ApiError ? e.message : m.common_error_network()),
		);
	}, []);

	async function act(key: string, fn: () => Promise<unknown>) {
		setBusy(key);
		setError("");
		try {
			await fn();
			await reload();
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy("");
		}
	}

	function startEdit(t: Team) {
		setEditing(t.id);
		setEditName(t.name);
	}

	async function saveEdit(id: string) {
		await act(id, () => api.updateTeam(id, { name: editName }));
		setEditing(null);
	}

	async function openMembers(t: Team) {
		if (memberTeam === t.id) {
			setMemberTeam(null);
			return;
		}
		setError("");
		try {
			const [u, mem] = await Promise.all([
				users.length ? Promise.resolve(users) : api.listUsers(),
				api.listTeamMembers(t.id),
			]);
			if (!users.length) setUsers(u ?? []);
			setMemberSel(mem.user_ids ?? []);
			setMemberTeam(t.id);
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_network());
		}
	}

	function toggleMember(userId: string) {
		setMemberSel((sel) =>
			sel.includes(userId)
				? sel.filter((id) => id !== userId)
				: [...sel, userId],
		);
	}

	async function saveMembers() {
		if (!memberTeam) return;
		setMemberBusy(true);
		setError("");
		try {
			await api.setTeamMembers(memberTeam, memberSel);
			setMemberTeam(null);
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setMemberBusy(false);
		}
	}

	if (teams === null) {
		return (
			<div className="grid place-items-center py-16">
				<Spinner />
			</div>
		);
	}

	return (
		<div className="max-w-2xl space-y-6">
			{error ? <p className="text-error text-sm">{error}</p> : null}

			<Card className="p-5">
				<div className="mb-4 flex items-start justify-between gap-4">
					<div className="min-w-0">
						<h2 className="font-medium">{m.teams_title()}</h2>
						<p className="mt-0.5 text-muted-foreground text-sm">
							{m.teams_desc()}
						</p>
					</div>
					<CreateTeamDialog onCreated={reload} />
				</div>
				<ul className="divide-y divide-border">
					{teams.map((t) => (
						<li key={t.id} className="py-3">
							<div className="flex items-center gap-3">
								{editing === t.id ? (
									<>
										<Input
											value={editName}
											onChange={(e) => setEditName(e.target.value)}
											className="max-w-xs"
										/>
										<Button
											size="sm"
											disabled={busy === t.id}
											onClick={() => saveEdit(t.id)}
										>
											{m.teams_save()}
										</Button>
										<Button
											variant="ghost"
											size="sm"
											onClick={() => setEditing(null)}
										>
											{m.teams_cancel()}
										</Button>
									</>
								) : (
									<>
										<div className="min-w-0 flex-1">
											<div className="truncate font-medium text-sm">
												{t.name}
											</div>
											<div className="truncate text-muted-foreground text-xs">
												{t.slug} ·{" "}
												{m.teams_projects_count({
													count: t.project_count ?? 0,
												})}
											</div>
										</div>
										<Button
											variant="ghost"
											size="sm"
											onClick={() => openMembers(t)}
										>
											{m.teams_members()}
										</Button>
										<Button
											variant="ghost"
											size="sm"
											onClick={() => startEdit(t)}
										>
											{m.teams_rename()}
										</Button>
										<Button
											variant="ghost"
											size="sm"
											disabled={busy === t.id}
											onClick={() => {
												if (confirm(m.teams_confirm_delete()))
													act(t.id, () => api.deleteTeam(t.id));
											}}
										>
											{m.teams_delete()}
										</Button>
									</>
								)}
							</div>
							{memberTeam === t.id ? (
								<div className="mt-3 rounded-md border border-border p-3">
									<div className="mb-2 font-medium text-muted-foreground text-xs">
										{m.teams_members_title()}
									</div>
									{users.length === 0 ? (
										<p className="text-muted-foreground text-sm">
											{m.teams_members_none()}
										</p>
									) : (
										<div className="grid gap-1.5 sm:grid-cols-2">
											{users.map((u) => (
												<label
													key={u.id}
													className="flex cursor-pointer items-center gap-2 text-sm"
												>
													<Checkbox
														checked={memberSel.includes(u.id)}
														onCheckedChange={() => toggleMember(u.id)}
													/>
													<UserAvatar
														name={u.display_name || u.email}
														size={20}
													/>
													<span className="min-w-0 flex-1 truncate">
														{u.display_name || u.email}
													</span>
												</label>
											))}
										</div>
									)}
									<div className="mt-3 flex justify-end gap-2">
										<Button
											variant="ghost"
											size="sm"
											onClick={() => setMemberTeam(null)}
										>
											{m.teams_cancel()}
										</Button>
										<Button
											size="sm"
											disabled={memberBusy}
											onClick={saveMembers}
										>
											{m.teams_save()}
										</Button>
									</div>
								</div>
							) : null}
						</li>
					))}
				</ul>
			</Card>
		</div>
	);
}

// CreateTeamDialog collects a team name and creates it, then refreshes the list.
function CreateTeamDialog({ onCreated }: { onCreated: () => Promise<void> }) {
	const [open, setOpen] = useState(false);
	const [name, setName] = useState("");
	const [busy, setBusy] = useState(false);
	const [err, setErr] = useState("");

	async function submit(e: FormEvent) {
		e.preventDefault();
		if (!name.trim()) return;
		setBusy(true);
		setErr("");
		try {
			await api.createTeam({ name: name.trim() });
			await onCreated();
			setName("");
			setOpen(false);
		} catch (e) {
			setErr(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy(false);
		}
	}

	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				setOpen(o);
				if (!o) {
					setName("");
					setErr("");
				}
			}}
		>
			<DialogTrigger asChild>
				<Button size="sm" className="shrink-0">
					<Plus className="size-4" />
					{m.teams_create_button()}
				</Button>
			</DialogTrigger>
			<DialogContent className="max-w-md">
				<DialogHeader title={m.teams_create_title()} />
				<form onSubmit={submit}>
					<Field id="team_name" label={m.teams_name()}>
						<Input
							id="team_name"
							autoFocus
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</Field>
					{err ? <p className="mt-3 text-error text-sm">{err}</p> : null}
					<DialogFooter>
						<DialogClose asChild>
							<Button type="button" variant="ghost" size="sm">
								{m.teams_cancel()}
							</Button>
						</DialogClose>
						<Button type="submit" size="sm" disabled={busy || !name.trim()}>
							{m.teams_create_button()}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}
