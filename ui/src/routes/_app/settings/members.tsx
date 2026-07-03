import { createFileRoute } from "@tanstack/react-router";
import { UserPlus } from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import { UserAvatar } from "#/components/UserAvatar";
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
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, api, type Invitation, type Member } from "#/lib/api";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/members")({
	component: MembersPage,
});

function inviteLink(token: string): string {
	return `${window.location.origin}/accept-invite?token=${token}`;
}

function MembersPage() {
	const meId = useAuth((s) => s.user?.id);
	const [members, setMembers] = useState<Member[] | null>(null);
	const [invites, setInvites] = useState<Invitation[]>([]);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState("");
	const [copied, setCopied] = useState("");

	async function reload() {
		const [ms, invs] = await Promise.all([
			api.listMembers(),
			api.listInvitations(),
		]);
		setMembers(ms ?? []);
		setInvites(invs ?? []);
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

	async function copy(token: string) {
		await navigator.clipboard.writeText(inviteLink(token));
		setCopied(token);
		setTimeout(() => setCopied(""), 1500);
	}

	if (members === null) {
		return (
			<div className="grid place-items-center py-16">
				<Spinner />
			</div>
		);
	}

	return (
		<div className="max-w-3xl space-y-6">
			{error ? <p className="text-error text-sm">{error}</p> : null}

			<Card className="p-5">
				<div className="mb-4 flex items-start justify-between gap-4">
					<div className="min-w-0">
						<h2 className="font-medium">{m.members_title()}</h2>
						<p className="mt-0.5 text-muted-foreground text-sm">
							{m.members_desc()}
						</p>
					</div>
					<InviteMemberDialog onInvited={reload} />
				</div>
				<ul className="divide-y divide-border">
					{members.map((u) => {
						const isSelf = u.id === meId;
						return (
							<li
								key={u.id}
								className="flex flex-col gap-3 py-3 sm:flex-row sm:items-center"
							>
								<div className="flex min-w-0 flex-1 items-center gap-3">
									<UserAvatar name={u.display_name || u.email} size={32} />
									<div className="min-w-0 flex-1">
										<div className="flex items-center gap-2">
											<span className="truncate font-medium text-sm">
												{u.display_name}
											</span>
											{isSelf ? (
												<span className="text-muted-foreground text-xs">
													({m.members_you()})
												</span>
											) : null}
											{!u.is_active ? (
												<span className="rounded-sm bg-accent px-1.5 py-0.5 text-[10px] text-muted-foreground uppercase">
													{m.members_status_inactive()}
												</span>
											) : null}
										</div>
										<div className="truncate text-muted-foreground text-xs">
											{u.email}
										</div>
									</div>
								</div>
								<div className="flex flex-wrap items-center gap-2 pl-11 sm:shrink-0 sm:pl-0">
									<Select
										aria-label={m.members_invite_role()}
										className="w-32"
										value={u.role}
										disabled={isSelf || busy === u.id}
										onChange={(e) =>
											act(u.id, () =>
												api.updateMember(u.id, { role: e.target.value }),
											)
										}
									>
										<option value="admin">{m.members_role_admin()}</option>
										<option value="member">{m.members_role_member()}</option>
									</Select>
									<Button
										variant="ghost"
										size="sm"
										disabled={isSelf || busy === u.id}
										onClick={() =>
											act(u.id, () =>
												api.updateMember(u.id, { is_active: !u.is_active }),
											)
										}
									>
										{u.is_active ? m.members_deactivate() : m.members_activate()}
									</Button>
									<Button
										variant="ghost"
										size="sm"
										disabled={isSelf || busy === u.id}
										onClick={() => {
											if (confirm(m.members_confirm_remove()))
												act(u.id, () => api.removeMember(u.id));
										}}
									>
										{m.members_remove()}
									</Button>
								</div>
							</li>
						);
					})}
				</ul>
			</Card>

			{invites.length > 0 ? (
				<Card className="p-5">
					<h2 className="font-medium">{m.members_invites_pending()}</h2>
					<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
						{m.members_invite_desc()}
					</p>
					<ul className="divide-y divide-border">
						{invites.map((inv) => (
							<li key={inv.id} className="flex items-center gap-3 py-2.5">
								<div className="min-w-0 flex-1">
									<div className="truncate text-sm">{inv.email}</div>
									<div className="text-muted-foreground text-xs">
										{inv.role === "admin"
											? m.members_role_admin()
											: m.members_role_member()}
									</div>
								</div>
								<Button
									variant="ghost"
									size="sm"
									onClick={() => copy(inv.token)}
								>
									{copied === inv.token
										? m.members_invite_copied()
										: m.members_invite_copy()}
								</Button>
								<Button
									variant="ghost"
									size="sm"
									disabled={busy === inv.id}
									onClick={() =>
										act(inv.id, () => api.revokeInvitation(inv.id))
									}
								>
									{m.members_invite_revoke()}
								</Button>
							</li>
						))}
					</ul>
				</Card>
			) : null}
		</div>
	);
}

// InviteMemberDialog collects an email + role and creates an invitation, then
// refreshes the list. Closes itself on success.
function InviteMemberDialog({ onInvited }: { onInvited: () => Promise<void> }) {
	const [open, setOpen] = useState(false);
	const [email, setEmail] = useState("");
	const [role, setRole] = useState("member");
	const [busy, setBusy] = useState(false);
	const [err, setErr] = useState("");

	function reset() {
		setEmail("");
		setRole("member");
		setErr("");
	}

	async function submit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setErr("");
		try {
			await api.inviteMember({ email, role });
			await onInvited();
			reset();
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
				if (!o) reset();
			}}
		>
			<DialogTrigger asChild>
				<Button size="sm" className="shrink-0">
					<UserPlus className="size-4" />
					{m.members_invite_button()}
				</Button>
			</DialogTrigger>
			<DialogContent className="max-w-md">
				<DialogHeader
					title={m.members_invite_title()}
					description={m.members_invite_desc()}
				/>
				<form onSubmit={submit}>
					<div className="space-y-4">
						<Field id="invite_email" label={m.members_invite_email()}>
							<Input
								id="invite_email"
								type="email"
								required
								autoFocus
								value={email}
								onChange={(e) => setEmail(e.target.value)}
							/>
						</Field>
						<Field id="invite_role" label={m.members_invite_role()}>
							<Select
								id="invite_role"
								value={role}
								onChange={(e) => setRole(e.target.value)}
							>
								<option value="member">{m.members_role_member()}</option>
								<option value="admin">{m.members_role_admin()}</option>
							</Select>
						</Field>
					</div>
					{err ? <p className="mt-3 text-error text-sm">{err}</p> : null}
					<DialogFooter>
						<DialogClose asChild>
							<Button type="button" variant="ghost" size="sm">
								{m.common_cancel()}
							</Button>
						</DialogClose>
						<Button type="submit" size="sm" disabled={busy || !email.trim()}>
							{m.members_invite_button()}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}
