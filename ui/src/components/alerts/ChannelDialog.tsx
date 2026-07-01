import { useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Checkbox } from "#/components/ui/checkbox";
import {
	Dialog,
	DialogContent,
	DialogFooter,
	DialogHeader,
} from "#/components/ui/dialog";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import { Switch } from "#/components/ui/switch";
import {
	type AlertChannel,
	type AlertChannelType,
	api,
	type Team,
	type User,
} from "#/lib/api";
import { m } from "#/translate/messages.js";

// Create (channel undefined) or edit a channel. Slack channels are created via
// the OAuth connect flow (Stage 2), so this form covers email + webhook.
export function ChannelDialog({
	projectId,
	open,
	onOpenChange,
	onSaved,
	channel,
}: {
	projectId: string;
	open: boolean;
	onOpenChange: (v: boolean) => void;
	onSaved: () => void;
	channel?: AlertChannel;
}) {
	const editing = !!channel;
	const [type, setType] = useState<AlertChannelType>("email");
	const [name, setName] = useState("");
	const [enabled, setEnabled] = useState(true);
	// email
	const [members, setMembers] = useState(true);
	const [recipients, setRecipients] = useState("");
	const [userIDs, setUserIDs] = useState<string[]>([]);
	const [teamIDs, setTeamIDs] = useState<string[]>([]);
	const [users, setUsers] = useState<User[]>([]);
	const [teams, setTeams] = useState<Team[]>([]);
	// webhook
	const [url, setUrl] = useState("");
	const [format, setFormat] = useState("generic");
	const [secret, setSecret] = useState("");
	const [hasSecret, setHasSecret] = useState(false);
	const [busy, setBusy] = useState(false);
	const [err, setErr] = useState("");

	useEffect(() => {
		if (!open) return;
		setErr("");
		setBusy(false);
		const c = channel?.config ?? {};
		setType(channel?.type ?? "email");
		setName(channel?.name ?? "");
		setEnabled(channel?.enabled ?? true);
		setMembers(c.members !== false);
		setRecipients(Array.isArray(c.recipients) ? c.recipients.join(", ") : "");
		setUserIDs(Array.isArray(c.user_ids) ? (c.user_ids as string[]) : []);
		setTeamIDs(Array.isArray(c.team_ids) ? (c.team_ids as string[]) : []);
		setUrl(typeof c.url === "string" ? c.url : "");
		setFormat(typeof c.format === "string" ? c.format : "generic");
		setSecret("");
		setHasSecret(c.has_secret === true);
		// Load the member/team pickers' options.
		api
			.listUsers()
			.then((u) => setUsers(u ?? []))
			.catch(() => {});
		api
			.listTeams()
			.then((t) => setTeams(t ?? []))
			.catch(() => {});
	}, [open, channel]);

	const toggleId = (
		setter: React.Dispatch<React.SetStateAction<string[]>>,
		id: string,
	) =>
		setter((sel) =>
			sel.includes(id) ? sel.filter((x) => x !== id) : [...sel, id],
		);

	function buildConfig(): Record<string, unknown> {
		if (type === "webhook") {
			const cfg: Record<string, unknown> = { url: url.trim(), format };
			if (secret.trim()) cfg.secret = secret.trim();
			return cfg;
		}
		// email
		const list = recipients
			.split(",")
			.map((s) => s.trim())
			.filter(Boolean);
		const cfg: Record<string, unknown> = { members, recipients: list };
		if (!members) {
			cfg.user_ids = userIDs;
			cfg.team_ids = teamIDs;
		}
		return cfg;
	}

	async function save() {
		setBusy(true);
		setErr("");
		try {
			const body = { type, name: name.trim(), enabled, config: buildConfig() };
			if (editing && channel) {
				await api.updateAlertChannel(projectId, channel.id, body);
			} else {
				await api.createAlertChannel(projectId, body);
			}
			onSaved();
			onOpenChange(false);
		} catch {
			setErr(m.common_error_network());
		} finally {
			setBusy(false);
		}
	}

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="max-w-md">
				<DialogHeader
					title={editing ? m.alerts_edit_channel() : m.alerts_new_channel()}
				/>
				<div className="space-y-3">
					<label className="flex cursor-pointer items-center justify-between gap-3 rounded-md border border-border px-3 py-2">
						<span className="font-medium text-sm">{m.alerts_enabled()}</span>
						<Switch checked={enabled} onCheckedChange={setEnabled} />
					</label>
					<Field id="ch-type" label={m.alerts_field_type()}>
						<Select
							id="ch-type"
							value={type}
							disabled={editing}
							onChange={(e) => setType(e.target.value as AlertChannelType)}
						>
							<option value="email">{m.alerts_channel_email()}</option>
							<option value="webhook">{m.alerts_channel_webhook()}</option>
						</Select>
					</Field>
					<Field id="ch-name" label={m.alerts_field_name()}>
						<Input
							id="ch-name"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</Field>

					{type === "email" ? (
						<>
							<label className="flex cursor-pointer items-center gap-2 text-sm">
								<Checkbox
									checked={members}
									onCheckedChange={(v) => setMembers(v === true)}
								/>
								{m.alerts_email_members()}
							</label>
							{!members ? (
								<>
									<div>
										<div className="mb-1.5 font-medium text-sm">
											{m.alerts_email_target_members()}
										</div>
										{users.length === 0 ? (
											<p className="text-muted-foreground text-xs">
												{m.alerts_email_no_members()}
											</p>
										) : (
											<div className="max-h-40 space-y-1 overflow-auto rounded-md border border-border p-2">
												{users.map((u) => (
													<label
														key={u.id}
														className="flex cursor-pointer items-center gap-2 text-sm"
													>
														<Checkbox
															checked={userIDs.includes(u.id)}
															onCheckedChange={() => toggleId(setUserIDs, u.id)}
														/>
														<span className="min-w-0 flex-1 truncate">
															{u.display_name || u.email}
														</span>
													</label>
												))}
											</div>
										)}
									</div>
									{teams.length > 0 ? (
										<div>
											<div className="mb-1.5 font-medium text-sm">
												{m.alerts_email_target_teams()}
											</div>
											<div className="max-h-40 space-y-1 overflow-auto rounded-md border border-border p-2">
												{teams.map((t) => (
													<label
														key={t.id}
														className="flex cursor-pointer items-center gap-2 text-sm"
													>
														<Checkbox
															checked={teamIDs.includes(t.id)}
															onCheckedChange={() => toggleId(setTeamIDs, t.id)}
														/>
														<span className="min-w-0 flex-1 truncate">
															{t.name}
														</span>
													</label>
												))}
											</div>
										</div>
									) : null}
									<Field id="ch-recipients" label={m.alerts_email_recipients()}>
										<Input
											id="ch-recipients"
											value={recipients}
											onChange={(e) => setRecipients(e.target.value)}
											placeholder="a@x.io, b@x.io"
										/>
									</Field>
								</>
							) : null}
						</>
					) : (
						<>
							<Field id="ch-url" label={m.alerts_webhook_url()}>
								<Input
									id="ch-url"
									value={url}
									onChange={(e) => setUrl(e.target.value)}
									placeholder="https://example.com/hook"
								/>
							</Field>
							<Field id="ch-format" label={m.alerts_webhook_format()}>
								<Select
									id="ch-format"
									value={format}
									onChange={(e) => setFormat(e.target.value)}
								>
									<option value="generic">{m.alerts_format_generic()}</option>
									<option value="sentry">{m.alerts_format_sentry()}</option>
								</Select>
							</Field>
							<Field id="ch-secret" label={m.alerts_webhook_secret()}>
								<Input
									id="ch-secret"
									type="password"
									value={secret}
									onChange={(e) => setSecret(e.target.value)}
									placeholder={hasSecret ? m.alerts_webhook_secret_set() : ""}
								/>
							</Field>
						</>
					)}

					{err ? <p className="text-error text-sm">{err}</p> : null}
				</div>
				<DialogFooter>
					<Button
						variant="secondary"
						onClick={() => onOpenChange(false)}
						disabled={busy}
					>
						{m.common_cancel()}
					</Button>
					<Button onClick={save} disabled={busy || !name.trim()}>
						{m.common_save()}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	);
}
