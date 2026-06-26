import { createFileRoute } from "@tanstack/react-router";
import { Pencil, Plus, Send, Trash2 } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { ChannelDialog } from "#/components/alerts/ChannelDialog";
import { RuleDialog } from "#/components/alerts/RuleDialog";
import { PageHeader } from "#/components/PageHeader";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import {
	channelTypeLabel,
	deliveryStatusColor,
	deliveryStatusLabel,
	triggerLabel,
} from "#/lib/alertLabels";
import {
	type AlertChannel,
	type AlertDelivery,
	type AlertRule,
	ApiError,
	api,
} from "#/lib/api";
import { cn } from "#/lib/cn";
import { relativeTime } from "#/lib/time";
import { useProject } from "#/lib/useProject";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/projects/$projectId/alerts/")({
	component: AlertsPage,
});

function AlertsPage() {
	const { projectId } = Route.useParams();
	const project = useProject(projectId);
	const isAdmin = useAuth((s) => s.user?.role === "admin");
	const [rules, setRules] = useState<AlertRule[] | null>(null);
	const [channels, setChannels] = useState<AlertChannel[]>([]);
	const [deliveries, setDeliveries] = useState<AlertDelivery[]>([]);
	const [error, setError] = useState("");
	const [ruleOpen, setRuleOpen] = useState(false);
	const [editRule, setEditRule] = useState<AlertRule | undefined>();
	const [chOpen, setChOpen] = useState(false);
	const [editCh, setEditCh] = useState<AlertChannel | undefined>();
	const [testMsg, setTestMsg] = useState("");

	const load = useCallback(() => {
		setError("");
		Promise.all([
			api.listAlertRules(projectId),
			api.listAlertChannels(projectId),
			api.listAlertDeliveries(projectId).catch(() => []),
		])
			.then(([r, c, d]) => {
				setRules(r ?? []);
				setChannels(c ?? []);
				setDeliveries(d ?? []);
			})
			.catch((e) =>
				setError(e instanceof ApiError ? e.message : m.common_error_network()),
			);
	}, [projectId]);

	useEffect(() => {
		load();
	}, [load]);

	// Surface the Slack OAuth callback outcome (?slack_connected / ?slack_error)
	// and strip the query so a refresh doesn't re-show it.
	useEffect(() => {
		const p = new URLSearchParams(window.location.search);
		if (p.get("slack_connected")) setTestMsg(m.alerts_slack_connected());
		else if (p.get("slack_error")) setTestMsg(m.alerts_slack_error());
		if (p.has("slack_connected") || p.has("slack_error")) {
			window.history.replaceState({}, "", window.location.pathname);
		}
	}, []);

	async function connectSlack() {
		setTestMsg("");
		try {
			const { url } = await api.connectSlack(projectId);
			window.location.href = url;
		} catch (e) {
			setTestMsg(
				e instanceof ApiError && e.code === "slack_not_configured"
					? m.alerts_slack_not_configured()
					: m.common_error_network(),
			);
		}
	}

	async function toggleRule(r: AlertRule) {
		await api.updateAlertRule(projectId, r.id, { ...r, enabled: !r.enabled });
		load();
	}
	async function removeRule(r: AlertRule) {
		if (!window.confirm(m.alerts_rule_delete_confirm())) return;
		await api.deleteAlertRule(projectId, r.id);
		load();
	}
	async function removeChannel(c: AlertChannel) {
		if (!window.confirm(m.alerts_channel_delete_confirm())) return;
		await api.deleteAlertChannel(projectId, c.id);
		load();
	}
	async function testChannel(c: AlertChannel) {
		setTestMsg("");
		try {
			const res = await api.testAlertChannel(projectId, c.id);
			setTestMsg(
				res.ok
					? m.alerts_test_ok()
					: m.alerts_test_failed({ error: res.error ?? "" }),
			);
		} catch {
			setTestMsg(m.common_error_network());
		}
	}

	const channelName = (id: string) =>
		channels.find((c) => c.id === id)?.name || id.slice(-6);

	return (
		<div className="p-3 sm:p-4">
			<PageHeader
				subtitle={m.alerts_subtitle()}
				docContext={project?.name}
				crumbs={[
					{ label: m.nav_projects(), to: "/projects" },
					{
						label: project?.name ?? projectId,
						to: "/projects/$projectId",
						params: { projectId },
					},
					{ label: m.alerts_title() },
				]}
			/>

			{error ? <p className="mb-4 text-error text-sm">{error}</p> : null}
			{rules === null ? (
				<div className="grid place-items-center py-16">
					<Spinner />
				</div>
			) : (
				<div className="space-y-6">
					{/* Rules */}
					<section>
						<div className="mb-2 flex items-center justify-between">
							<h2 className="font-medium text-sm">{m.alerts_rules()}</h2>
							{isAdmin ? (
								<Button
									size="sm"
									variant="secondary"
									onClick={() => {
										setEditRule(undefined);
										setRuleOpen(true);
									}}
								>
									<Plus className="size-4" />
									{m.alerts_new_rule()}
								</Button>
							) : null}
						</div>
						{rules.length === 0 ? (
							<p className="text-muted text-sm">{m.alerts_no_rules()}</p>
						) : (
							<div className="space-y-2">
								{rules.map((r) => (
									<Card key={r.id} className="flex items-center gap-3 p-3">
										<button
											type="button"
											disabled={!isAdmin}
											onClick={() => toggleRule(r)}
											className={cn(
												"size-2.5 shrink-0 rounded-full",
												r.enabled ? "bg-success" : "bg-border",
											)}
											aria-label={
												r.enabled ? m.alerts_enabled() : m.alerts_disabled()
											}
										/>
										<div className="min-w-0 flex-1">
											<div className="truncate font-medium text-sm">
												{r.name || triggerLabel(r.trigger)}
											</div>
											<div className="truncate text-muted text-xs">
												{triggerLabel(r.trigger)}
												{r.environment ? ` · ${r.environment}` : ""}
												{r.min_level ? ` · ≥${r.min_level}` : ""}
												{r.channel_ids.length > 0
													? ` · ${r.channel_ids.map(channelName).join(", ")}`
													: ""}
											</div>
										</div>
										{isAdmin ? (
											<>
												<Button
													variant="ghost"
													size="sm"
													onClick={() => {
														setEditRule(r);
														setRuleOpen(true);
													}}
												>
													<Pencil className="size-4" />
												</Button>
												<Button
													variant="ghost"
													size="sm"
													onClick={() => removeRule(r)}
												>
													<Trash2 className="size-4" />
												</Button>
											</>
										) : null}
									</Card>
								))}
							</div>
						)}
					</section>

					{/* Channels */}
					<section>
						<div className="mb-2 flex items-center justify-between">
							<h2 className="font-medium text-sm">{m.alerts_channels()}</h2>
							{isAdmin ? (
								<div className="flex gap-2">
									<Button size="sm" variant="ghost" onClick={connectSlack}>
										{m.alerts_connect_slack()}
									</Button>
									<Button
										size="sm"
										variant="secondary"
										onClick={() => {
											setEditCh(undefined);
											setChOpen(true);
										}}
									>
										<Plus className="size-4" />
										{m.alerts_new_channel()}
									</Button>
								</div>
							) : null}
						</div>
						{testMsg ? (
							<p className="mb-2 text-muted text-xs">{testMsg}</p>
						) : null}
						{channels.length === 0 ? (
							<p className="text-muted text-sm">{m.alerts_no_channels()}</p>
						) : (
							<div className="space-y-2">
								{channels.map((c) => (
									<Card key={c.id} className="flex items-center gap-3 p-3">
										<span
											className={cn(
												"size-2.5 shrink-0 rounded-full",
												c.enabled ? "bg-success" : "bg-border",
											)}
										/>
										<div className="min-w-0 flex-1">
											<div className="truncate font-medium text-sm">
												{c.name || channelTypeLabel(c.type)}
											</div>
											<div className="text-muted text-xs">
												{channelTypeLabel(c.type)}
											</div>
										</div>
										{isAdmin ? (
											<>
												<Button
													variant="ghost"
													size="sm"
													onClick={() => testChannel(c)}
												>
													<Send className="size-4" />
													{m.alerts_test()}
												</Button>
												<Button
													variant="ghost"
													size="sm"
													onClick={() => {
														setEditCh(c);
														setChOpen(true);
													}}
												>
													<Pencil className="size-4" />
												</Button>
												<Button
													variant="ghost"
													size="sm"
													onClick={() => removeChannel(c)}
												>
													<Trash2 className="size-4" />
												</Button>
											</>
										) : null}
									</Card>
								))}
							</div>
						)}
					</section>

					{/* Delivery log */}
					<section>
						<h2 className="mb-2 font-medium text-sm">
							{m.alerts_deliveries()}
						</h2>
						{deliveries.length === 0 ? (
							<p className="text-muted text-sm">{m.alerts_no_deliveries()}</p>
						) : (
							<Card className="divide-y divide-border">
								{deliveries.map((d) => (
									<div key={d.id} className="flex items-center gap-3 px-3 py-2">
										<span
											className={cn(
												"w-14 shrink-0 font-medium text-xs",
												deliveryStatusColor(d.status),
											)}
										>
											{deliveryStatusLabel(d.status)}
										</span>
										<span className="w-16 shrink-0 text-muted text-xs">
											{channelTypeLabel(d.channel_type)}
										</span>
										<span className="min-w-0 flex-1 truncate text-sm">
											{d.subject}
											{d.error ? (
												<span className="text-error"> — {d.error}</span>
											) : null}
										</span>
										<span className="shrink-0 text-muted text-xs">
											{relativeTime(d.created_at)}
										</span>
									</div>
								))}
							</Card>
						)}
					</section>
				</div>
			)}

			<RuleDialog
				projectId={projectId}
				channels={channels}
				open={ruleOpen}
				onOpenChange={setRuleOpen}
				onSaved={load}
				rule={editRule}
			/>
			<ChannelDialog
				projectId={projectId}
				open={chOpen}
				onOpenChange={setChOpen}
				onSaved={load}
				channel={editCh}
			/>
		</div>
	);
}
