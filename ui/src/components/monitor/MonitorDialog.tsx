import { Plus, X } from "lucide-react";
import { useEffect, useState } from "react";
import { MonitorStatusBadge } from "#/components/MonitorStatusBadge";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogClose,
	DialogContent,
	DialogFooter,
	DialogHeader,
} from "#/components/ui/dialog";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Label } from "#/components/ui/label";
import { Select } from "#/components/ui/select";
import { ApiError, api, type Monitor, type UptimeResult } from "#/lib/api";
import { m } from "#/translate/messages.js";

const METHODS = ["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"];
type HeaderRow = { name: string; value: string };

// Create (monitor undefined) or edit (monitor given) a monitor in a modal.
// Uptime monitors expose the full HTTP config + a live "Test endpoint"; cron
// monitors only rename here (their schedule comes from check-ins).
export function MonitorDialog({
	projectId,
	open,
	onOpenChange,
	onSaved,
	monitor,
}: {
	projectId: string;
	open: boolean;
	onOpenChange: (v: boolean) => void;
	onSaved: () => void;
	monitor?: Monitor;
}) {
	const editing = !!monitor;
	const isCron = monitor?.type === "cron";

	const [name, setName] = useState("");
	const [url, setUrl] = useState("");
	const [method, setMethod] = useState("GET");
	const [interval, setIntervalVal] = useState("60");
	const [timeoutMs, setTimeoutMs] = useState("10000");
	const [expected, setExpected] = useState("0");
	const [headers, setHeaders] = useState<HeaderRow[]>([]);
	const [authType, setAuthType] = useState("none");
	const [authUsername, setAuthUsername] = useState("");
	const [authSecret, setAuthSecret] = useState("");
	const [busy, setBusy] = useState(false);
	const [testing, setTesting] = useState(false);
	const [result, setResult] = useState<UptimeResult | null>(null);
	const [err, setErr] = useState("");

	// Seed from the monitor (edit) or defaults (create) whenever it opens.
	useEffect(() => {
		if (!open) return;
		setResult(null);
		setErr("");
		setName(monitor?.name ?? "");
		setUrl(monitor?.url ?? "");
		setMethod(monitor?.method || "GET");
		setIntervalVal(String(monitor?.interval_seconds || 60));
		setTimeoutMs(String(monitor?.timeout_ms || 10000));
		setExpected(String(monitor?.expected_status ?? 0));
		setHeaders(
			monitor?.headers
				? Object.entries(monitor.headers).map(([n, v]) => ({
						name: n,
						value: v,
					}))
				: [],
		);
		setAuthType(monitor?.auth_type || "none");
		setAuthUsername(monitor?.auth_username ?? "");
		setAuthSecret("");
	}, [open, monitor]);

	// Headers + auth payload shared by Test and Save. On edit, the auth secret is
	// only sent when the user types a new one (blank keeps the stored secret).
	function extra(includeBlankSecret: boolean) {
		const h: Record<string, string> = {};
		for (const row of headers) {
			if (row.name.trim()) h[row.name.trim()] = row.value;
		}
		const authChosen = authType !== "none";
		const out: Record<string, unknown> = {
			headers: h,
			auth_type: authChosen ? authType : "",
			auth_username: authUsername,
		};
		if (authChosen && (authSecret !== "" || includeBlankSecret)) {
			out.auth_secret = authSecret;
		}
		return out;
	}

	async function test() {
		if (testing || !url.trim()) return;
		setTesting(true);
		setErr("");
		setResult(null);
		try {
			setResult(
				await api.testMonitor(projectId, {
					url: url.trim(),
					method,
					timeout_ms: Number(timeoutMs) || 10000,
					expected_status: Number(expected) || 0,
					// Test always sends the typed secret (or blank).
					...extra(true),
				}),
			);
		} catch (e) {
			setErr(e instanceof ApiError ? e.message : m.common_error_network());
		} finally {
			setTesting(false);
		}
	}

	async function save() {
		if (busy) return;
		if (!isCron && !url.trim()) return;
		setBusy(true);
		setErr("");
		try {
			if (editing) {
				const patch: Record<string, unknown> = { name: name.trim() };
				if (!isCron) {
					Object.assign(patch, {
						url: url.trim(),
						method,
						interval_seconds: Number(interval) || 60,
						timeout_ms: Number(timeoutMs) || 10000,
						expected_status: Number(expected) || 0,
						...extra(false),
					});
				}
				await api.updateMonitor(projectId, monitor.id, patch);
			} else {
				await api.createMonitor(projectId, {
					type: "uptime",
					name: name.trim(),
					url: url.trim(),
					method,
					interval_seconds: Number(interval) || 60,
					timeout_ms: Number(timeoutMs) || 10000,
					expected_status: Number(expected) || 0,
					...extra(false),
				});
			}
			onSaved();
		} catch (e) {
			setErr(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy(false);
		}
	}

	return (
		<Dialog open={open} onOpenChange={onOpenChange}>
			<DialogContent className="max-h-[88vh] overflow-y-auto">
				<DialogHeader
					title={editing ? m.monitor_edit_title() : m.monitor_dialog_title()}
					description={editing ? undefined : m.monitor_dialog_desc()}
				/>
				<div className="space-y-3">
					<Field id="mon-name" label={m.monitor_form_name()}>
						<Input
							id="mon-name"
							className="w-full"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</Field>

					{isCron ? (
						<p className="text-muted-foreground text-sm">
							{m.monitor_cron_note()}
						</p>
					) : (
						<>
							<Field id="mon-url" label={m.monitor_form_url()} required>
								<Input
									id="mon-url"
									className="w-full font-mono"
									placeholder="https://api.example.com/health"
									value={url}
									onChange={(e) => setUrl(e.target.value)}
								/>
							</Field>

							<div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
								<div className="flex flex-col gap-1.5">
									<Label htmlFor="mon-method" className="truncate">
										{m.monitor_form_method()}
									</Label>
									<Select
										id="mon-method"
										value={method}
										onChange={(e) => setMethod(e.target.value)}
									>
										{METHODS.map((mth) => (
											<option key={mth} value={mth}>
												{mth}
											</option>
										))}
									</Select>
								</div>
								<div className="flex flex-col gap-1.5">
									<Label htmlFor="mon-interval" className="truncate">
										{m.monitor_form_interval()}
									</Label>
									<Input
										id="mon-interval"
										type="number"
										value={interval}
										onChange={(e) => setIntervalVal(e.target.value)}
									/>
								</div>
								<div className="flex flex-col gap-1.5">
									<Label htmlFor="mon-timeout" className="truncate">
										{m.monitor_form_timeout()}
									</Label>
									<Input
										id="mon-timeout"
										type="number"
										value={timeoutMs}
										onChange={(e) => setTimeoutMs(e.target.value)}
									/>
								</div>
								<div className="flex flex-col gap-1.5">
									<Label htmlFor="mon-expected" className="truncate">
										{m.monitor_form_expected()}
									</Label>
									<Input
										id="mon-expected"
										type="number"
										value={expected}
										onChange={(e) => setExpected(e.target.value)}
									/>
									<p className="text-muted-foreground text-xs">
										{m.monitor_form_expected_hint()}
									</p>
								</div>
							</div>

							<div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
								<Field id="mon-auth" label={m.monitor_form_auth()}>
									<Select
										id="mon-auth"
										value={authType}
										onChange={(e) => setAuthType(e.target.value)}
									>
										<option value="none">{m.monitor_auth_none()}</option>
										<option value="basic">{m.monitor_auth_basic()}</option>
										<option value="bearer">{m.monitor_auth_bearer()}</option>
									</Select>
								</Field>
								{authType === "basic" ? (
									<>
										<Field id="mon-user" label={m.monitor_form_username()}>
											<Input
												id="mon-user"
												value={authUsername}
												onChange={(e) => setAuthUsername(e.target.value)}
											/>
										</Field>
										<Field id="mon-pass" label={m.monitor_form_password()}>
											<Input
												id="mon-pass"
												type="password"
												placeholder={
													monitor?.has_auth_secret
														? m.monitor_secret_unchanged()
														: undefined
												}
												value={authSecret}
												onChange={(e) => setAuthSecret(e.target.value)}
											/>
										</Field>
									</>
								) : null}
								{authType === "bearer" ? (
									<div className="sm:col-span-2">
										<Field id="mon-token" label={m.monitor_form_token()}>
											<Input
												id="mon-token"
												type="password"
												className="w-full"
												placeholder={
													monitor?.has_auth_secret
														? m.monitor_secret_unchanged()
														: undefined
												}
												value={authSecret}
												onChange={(e) => setAuthSecret(e.target.value)}
											/>
										</Field>
									</div>
								) : null}
							</div>

							<div>
								<div className="mb-1 font-medium text-foreground text-sm">
									{m.monitor_form_headers()}
								</div>
								<div className="space-y-2">
									{headers.map((row, i) => (
										// biome-ignore lint/suspicious/noArrayIndexKey: editable rows keyed by position
										<div key={i} className="flex items-center gap-2">
											<Input
												className="flex-1 font-mono"
												placeholder={m.monitor_form_header_name()}
												value={row.name}
												onChange={(e) =>
													setHeaders((hs) =>
														hs.map((r, j) =>
															j === i ? { ...r, name: e.target.value } : r,
														),
													)
												}
											/>
											<Input
												className="flex-1 font-mono"
												placeholder={m.monitor_form_header_value()}
												value={row.value}
												onChange={(e) =>
													setHeaders((hs) =>
														hs.map((r, j) =>
															j === i ? { ...r, value: e.target.value } : r,
														),
													)
												}
											/>
											<button
												type="button"
												aria-label={m.common_remove()}
												className="shrink-0 cursor-pointer text-muted-foreground hover:text-error"
												onClick={() =>
													setHeaders((hs) => hs.filter((_, j) => j !== i))
												}
											>
												<X className="size-4" />
											</button>
										</div>
									))}
									<Button
										type="button"
										variant="ghost"
										size="sm"
										onClick={() =>
											setHeaders((hs) => [...hs, { name: "", value: "" }])
										}
									>
										<Plus className="size-3.5" />
										{m.monitor_form_add_header()}
									</Button>
								</div>
							</div>

							<div className="flex items-center gap-3">
								<Button
									variant="secondary"
									size="sm"
									disabled={testing || !url.trim()}
									onClick={test}
								>
									{testing ? m.monitor_form_testing() : m.monitor_form_test()}
								</Button>
								{result ? (
									<span className="flex items-center gap-2 text-xs">
										<MonitorStatusBadge status={result.status} />
										<span className="text-muted-foreground">
											{result.error
												? result.error
												: `${result.status_code} · ${result.latency_ms}ms`}
										</span>
									</span>
								) : null}
							</div>
						</>
					)}

					{err ? <p className="text-error text-sm">{err}</p> : null}
				</div>
				<DialogFooter>
					<DialogClose asChild>
						<Button variant="secondary" size="sm">
							{m.monitor_form_cancel()}
						</Button>
					</DialogClose>
					<Button
						size="sm"
						disabled={busy || (!isCron && !url.trim())}
						onClick={save}
					>
						{editing ? m.monitor_save() : m.monitor_form_create()}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	);
}
