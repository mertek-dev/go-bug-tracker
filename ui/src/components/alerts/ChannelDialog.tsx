import { useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogFooter,
	DialogHeader,
} from "#/components/ui/dialog";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Select } from "#/components/ui/select";
import { type AlertChannel, type AlertChannelType, api } from "#/lib/api";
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
		setUrl(typeof c.url === "string" ? c.url : "");
		setFormat(typeof c.format === "string" ? c.format : "generic");
		setSecret("");
		setHasSecret(c.has_secret === true);
	}, [open, channel]);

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
		return { members, recipients: list };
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
							<label className="flex items-center gap-2 text-sm">
								<input
									type="checkbox"
									checked={members}
									onChange={(e) => setMembers(e.target.checked)}
								/>
								{m.alerts_email_members()}
							</label>
							{!members ? (
								<Field id="ch-recipients" label={m.alerts_email_recipients()}>
									<Input
										id="ch-recipients"
										value={recipients}
										onChange={(e) => setRecipients(e.target.value)}
										placeholder="a@x.io, b@x.io"
									/>
								</Field>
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

					<label className="flex items-center gap-2 text-sm">
						<input
							type="checkbox"
							checked={enabled}
							onChange={(e) => setEnabled(e.target.checked)}
						/>
						{m.alerts_enabled()}
					</label>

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
