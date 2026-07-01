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
	channelTypeLabel,
	LEVELS,
	TRIGGERS,
	triggerLabel,
} from "#/lib/alertLabels";
import {
	type AlertChannel,
	type AlertRule,
	type AlertTrigger,
	api,
} from "#/lib/api";
import { m } from "#/translate/messages.js";

// Create (rule undefined) or edit an alert rule. Volume-spike rules expose the
// threshold inputs; all rules pick which channels they fan out to.
export function RuleDialog({
	projectId,
	channels,
	open,
	onOpenChange,
	onSaved,
	rule,
}: {
	projectId: string;
	channels: AlertChannel[];
	open: boolean;
	onOpenChange: (v: boolean) => void;
	onSaved: () => void;
	rule?: AlertRule;
}) {
	const editing = !!rule;
	const [name, setName] = useState("");
	const [trigger, setTrigger] = useState<AlertTrigger>("new_issue");
	const [enabled, setEnabled] = useState(true);
	const [environment, setEnvironment] = useState("");
	const [minLevel, setMinLevel] = useState("");
	const [thresholdCount, setThresholdCount] = useState("100");
	const [thresholdWindow, setThresholdWindow] = useState("5");
	const [rateLimit, setRateLimit] = useState("0");
	const [selected, setSelected] = useState<string[]>([]);
	const [busy, setBusy] = useState(false);
	const [err, setErr] = useState("");

	useEffect(() => {
		if (!open) return;
		setErr("");
		setBusy(false);
		setName(rule?.name ?? "");
		setTrigger(rule?.trigger ?? "new_issue");
		setEnabled(rule?.enabled ?? true);
		setEnvironment(rule?.environment ?? "");
		setMinLevel(rule?.min_level ?? "");
		setThresholdCount(String(rule?.threshold_count || 100));
		setThresholdWindow(String(rule?.threshold_window || 5));
		setRateLimit(String(rule?.rate_limit_minutes || 0));
		setSelected(rule?.channel_ids ?? []);
	}, [open, rule]);

	function toggleChannel(id: string) {
		setSelected((s) =>
			s.includes(id) ? s.filter((x) => x !== id) : [...s, id],
		);
	}

	async function save() {
		setBusy(true);
		setErr("");
		try {
			const body = {
				name: name.trim(),
				trigger,
				enabled,
				environment: environment.trim(),
				min_level: minLevel,
				threshold_count:
					trigger === "volume_spike" ? Number(thresholdCount) || 0 : 0,
				threshold_window:
					trigger === "volume_spike" ? Number(thresholdWindow) || 0 : 0,
				rate_limit_minutes: Number(rateLimit) || 0,
				channel_ids: selected,
			};
			if (editing && rule) {
				await api.updateAlertRule(projectId, rule.id, body);
			} else {
				await api.createAlertRule(projectId, body);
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
					title={editing ? m.alerts_edit_rule() : m.alerts_new_rule()}
				/>
				<div className="space-y-3">
					<label className="flex cursor-pointer items-center justify-between gap-3 rounded-md border border-border px-3 py-2">
						<span className="font-medium text-sm">{m.alerts_enabled()}</span>
						<Switch checked={enabled} onCheckedChange={setEnabled} />
					</label>
					<Field id="r-name" label={m.alerts_field_name()}>
						<Input
							id="r-name"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</Field>
					<Field id="r-trigger" label={m.alerts_field_trigger()}>
						<Select
							id="r-trigger"
							value={trigger}
							onChange={(e) => setTrigger(e.target.value as AlertTrigger)}
						>
							{TRIGGERS.map((t) => (
								<option key={t} value={t}>
									{triggerLabel(t)}
								</option>
							))}
						</Select>
					</Field>

					{trigger === "volume_spike" ? (
						<div className="grid grid-cols-2 gap-3">
							<Field id="r-count" label={m.alerts_field_threshold_count()}>
								<Input
									id="r-count"
									type="number"
									value={thresholdCount}
									onChange={(e) => setThresholdCount(e.target.value)}
								/>
							</Field>
							<Field id="r-window" label={m.alerts_field_threshold_window()}>
								<Input
									id="r-window"
									type="number"
									value={thresholdWindow}
									onChange={(e) => setThresholdWindow(e.target.value)}
								/>
							</Field>
						</div>
					) : (
						<Field id="r-level" label={m.alerts_field_min_level()}>
							<Select
								id="r-level"
								value={minLevel}
								onChange={(e) => setMinLevel(e.target.value)}
							>
								<option value="">{m.alerts_level_any()}</option>
								{LEVELS.map((l) => (
									<option key={l} value={l}>
										{l}
									</option>
								))}
							</Select>
						</Field>
					)}

					<div className="grid grid-cols-2 gap-3">
						<Field id="r-env" label={m.alerts_field_environment()}>
							<Input
								id="r-env"
								value={environment}
								onChange={(e) => setEnvironment(e.target.value)}
								placeholder={m.alerts_env_any()}
							/>
						</Field>
						<Field id="r-rate" label={m.alerts_field_rate_limit()}>
							<Input
								id="r-rate"
								type="number"
								value={rateLimit}
								onChange={(e) => setRateLimit(e.target.value)}
							/>
						</Field>
					</div>

					<div>
						<div className="mb-1.5 font-medium text-sm">
							{m.alerts_field_channels()}
						</div>
						{channels.length === 0 ? (
							<p className="text-muted-foreground text-xs">
								{m.alerts_no_channels_hint()}
							</p>
						) : (
							<div className="space-y-1">
								{channels.map((ch) => (
									<label
										key={ch.id}
										className="flex cursor-pointer items-center gap-2 text-sm"
									>
										<Checkbox
											checked={selected.includes(ch.id)}
											onCheckedChange={() => toggleChannel(ch.id)}
										/>
										<span className="text-muted-foreground text-xs">
											[{channelTypeLabel(ch.type)}]
										</span>
										{ch.name || ch.type}
									</label>
								))}
							</div>
						)}
					</div>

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
