import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Input } from "#/components/ui/input";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, type ApiToken, api, type Session } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/security")({
	component: SecurityPage,
});

function SecurityPage() {
	return (
		<div className="max-w-2xl space-y-6">
			<SessionsCard />
			<TwoFactorCard />
			<TokensCard />
		</div>
	);
}

function SessionsCard() {
	const navigate = useNavigate();
	const logout = useAuth((s) => s.logout);
	const [sessions, setSessions] = useState<Session[] | null>(null);
	const [busy, setBusy] = useState("");

	useEffect(() => {
		let active = true;
		api
			.listSessions()
			.then((s) => active && setSessions(s ?? []))
			.catch(() => active && setSessions([]));
		return () => {
			active = false;
		};
	}, []);

	async function revoke(s: Session) {
		setBusy(s.id);
		try {
			await api.revokeSession(s.id);
			if (s.current) {
				await logout().catch(() => {});
				navigate({ to: "/login" });
				return;
			}
			setSessions((cur) => (cur ?? []).filter((x) => x.id !== s.id));
		} finally {
			setBusy("");
		}
	}

	return (
		<Card className="p-5">
			<h2 className="font-medium">{m.settings_sessions_title()}</h2>
			<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
				{m.settings_sessions_desc()}
			</p>
			{sessions === null ? (
				<div className="grid place-items-center py-8">
					<Spinner />
				</div>
			) : sessions.length === 0 ? (
				<p className="text-muted-foreground text-sm">
					{m.settings_sessions_empty()}
				</p>
			) : (
				<ul className="divide-y divide-border">
					{sessions.map((s) => (
						<li key={s.id} className="flex items-center gap-3 py-3">
							<div className="min-w-0 flex-1">
								<div className="flex items-center gap-2">
									<span className="truncate text-sm">
										{s.user_agent || m.settings_session_unknown()}
									</span>
									{s.current ? (
										<span className="whitespace-nowrap rounded-sm bg-primary/10 px-1.5 py-0.5 text-[10px] text-primary">
											{m.settings_session_current()}
										</span>
									) : null}
								</div>
								<div className="text-muted-foreground text-xs">
									{s.ip ? `${s.ip} · ` : ""}
									{relativeTime(s.created_at)}
								</div>
							</div>
							<Button
								variant="ghost"
								size="sm"
								disabled={busy === s.id}
								onClick={() => revoke(s)}
							>
								{m.settings_session_revoke()}
							</Button>
						</li>
					))}
				</ul>
			)}
		</Card>
	);
}

function TwoFactorCard() {
	const user = useAuth((s) => s.user);
	const setUser = useAuth((s) => s.setUser);
	const enabled = user?.totp_enabled ?? false;

	const [enroll, setEnroll] = useState<{ qr?: string; secret: string } | null>(
		null,
	);
	const [disabling, setDisabling] = useState(false);
	const [code, setCode] = useState("");
	const [busy, setBusy] = useState(false);
	const [error, setError] = useState("");
	const [codes, setCodes] = useState<string[] | null>(null);
	const [remaining, setRemaining] = useState<number | null>(null);

	async function refreshUser() {
		const me = await api.me();
		setUser(me);
	}

	async function refreshRemaining() {
		try {
			setRemaining((await api.recoveryStatus()).remaining);
		} catch {
			/* ignore */
		}
	}

	// biome-ignore lint/correctness/useExhaustiveDependencies: refreshRemaining reruns only when `enabled` flips
	useEffect(() => {
		if (enabled) refreshRemaining();
	}, [enabled]);

	async function regenerate() {
		setBusy(true);
		setError("");
		try {
			setCodes((await api.regenerateRecoveryCodes()).recovery_codes);
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	async function begin() {
		setBusy(true);
		setError("");
		try {
			const r = await api.begin2FA();
			setEnroll({ qr: r.qr_png, secret: r.secret });
		} finally {
			setBusy(false);
		}
	}

	async function confirm(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			const r = await api.enable2FA(code);
			await refreshUser();
			setEnroll(null);
			setCode("");
			setCodes(r.recovery_codes);
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	async function disable(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			await api.disable2FA(code);
			await refreshUser();
			setDisabling(false);
			setCode("");
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	return (
		<Card className="p-5">
			<h2 className="font-medium">{m.security_2fa_title()}</h2>
			<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
				{m.security_2fa_desc()}
			</p>

			{codes ? (
				<div className="space-y-3">
					<h3 className="font-medium text-sm">
						{m.security_2fa_recovery_title()}
					</h3>
					<p className="text-muted-foreground text-sm">
						{m.security_2fa_recovery_desc()}
					</p>
					<ul className="grid grid-cols-2 gap-1 rounded-md border border-border bg-background p-3 font-mono text-foreground text-sm">
						{codes.map((c) => (
							<li key={c}>{c}</li>
						))}
					</ul>
					<p className="text-muted-foreground text-xs">
						{m.security_2fa_recovery_hint()}
					</p>
					<Button
						size="sm"
						onClick={() => {
							setCodes(null);
							refreshRemaining();
						}}
					>
						{m.security_2fa_recovery_done()}
					</Button>
				</div>
			) : enabled ? (
				disabling ? (
					<form onSubmit={disable} className="space-y-3">
						<p className="text-sm">{m.security_2fa_disable_prompt()}</p>
						<TotpInput value={code} onChange={setCode} />
						{error ? <p className="text-error text-sm">{error}</p> : null}
						<div className="flex gap-2">
							<Button type="submit" size="sm" disabled={busy}>
								{m.security_2fa_disable()}
							</Button>
							<Button
								type="button"
								variant="ghost"
								size="sm"
								onClick={() => setDisabling(false)}
							>
								{m.security_cancel()}
							</Button>
						</div>
					</form>
				) : (
					<div className="flex items-center justify-between gap-3">
						<div>
							<div className="text-sm text-success">{m.security_2fa_on()}</div>
							{remaining !== null ? (
								<div className="text-muted-foreground text-xs">
									{m.security_2fa_recovery_remaining({ count: remaining })}
								</div>
							) : null}
						</div>
						<div className="flex gap-2">
							<Button
								variant="secondary"
								size="sm"
								disabled={busy}
								onClick={regenerate}
							>
								{m.security_2fa_regenerate()}
							</Button>
							<Button
								variant="ghost"
								size="sm"
								onClick={() => setDisabling(true)}
							>
								{m.security_2fa_disable()}
							</Button>
						</div>
					</div>
				)
			) : enroll ? (
				<form onSubmit={confirm} className="space-y-3">
					<p className="text-muted-foreground text-sm">
						{m.security_2fa_scan()}
					</p>
					{enroll.qr ? (
						<img
							src={enroll.qr}
							alt="2FA QR"
							className="rounded-md border border-border bg-white p-2"
							width={180}
							height={180}
						/>
					) : null}
					<code className="block break-all rounded-sm border border-border bg-background px-2 py-1 font-mono text-foreground text-xs">
						{enroll.secret}
					</code>
					<TotpInput value={code} onChange={setCode} />
					{error ? <p className="text-error text-sm">{error}</p> : null}
					<div className="flex gap-2">
						<Button type="submit" size="sm" disabled={busy}>
							{m.security_2fa_confirm()}
						</Button>
						<Button
							type="button"
							variant="ghost"
							size="sm"
							onClick={() => setEnroll(null)}
						>
							{m.security_cancel()}
						</Button>
					</div>
				</form>
			) : (
				<Button size="sm" disabled={busy} onClick={begin}>
					{m.security_2fa_enable()}
				</Button>
			)}
		</Card>
	);
}

function TotpInput({
	value,
	onChange,
}: {
	value: string;
	onChange: (v: string) => void;
}) {
	return (
		<Input
			aria-label={m.security_2fa_code()}
			placeholder={m.security_2fa_code()}
			inputMode="numeric"
			autoComplete="one-time-code"
			className="max-w-40"
			value={value}
			onChange={(e) => onChange(e.target.value)}
		/>
	);
}

function TokensCard() {
	const [tokens, setTokens] = useState<ApiToken[] | null>(null);
	const [name, setName] = useState("");
	const [busy, setBusy] = useState(false);
	const [fresh, setFresh] = useState("");

	async function reload() {
		setTokens((await api.listTokens()) ?? []);
	}

	// biome-ignore lint/correctness/useExhaustiveDependencies: reload is stable; load once on mount
	useEffect(() => {
		reload().catch(() => setTokens([]));
	}, []);

	async function create(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		try {
			const t = await api.createToken(name.trim() || "token");
			setFresh(t.token);
			setName("");
			await reload();
		} finally {
			setBusy(false);
		}
	}

	async function revoke(id: string) {
		setBusy(true);
		try {
			await api.revokeToken(id);
			await reload();
		} finally {
			setBusy(false);
		}
	}

	return (
		<Card className="p-5">
			<h2 className="font-medium">{m.security_tokens_title()}</h2>
			<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
				{m.security_tokens_desc()}
			</p>

			{fresh ? (
				<div className="mb-4 rounded-md border border-primary/40 bg-primary/10/40 p-3">
					<p className="mb-1 text-muted-foreground text-xs">
						{m.security_token_new_desc()}
					</p>
					<code className="block break-all font-mono text-foreground text-xs">
						{fresh}
					</code>
				</div>
			) : null}

			{tokens && tokens.length > 0 ? (
				<ul className="mb-4 divide-y divide-border">
					{tokens.map((t) => (
						<li key={t.id} className="flex items-center gap-3 py-2.5">
							<div className="min-w-0 flex-1">
								<div className="truncate text-sm">{t.name}</div>
								<div className="text-muted-foreground text-xs">
									{relativeTime(t.created_at)} ·{" "}
									{t.last_used_at
										? m.security_token_last_used({
												when: relativeTime(t.last_used_at),
											})
										: m.security_token_never_used()}
								</div>
							</div>
							<Button
								variant="ghost"
								size="sm"
								disabled={busy}
								onClick={() => revoke(t.id)}
							>
								{m.security_token_revoke()}
							</Button>
						</li>
					))}
				</ul>
			) : tokens && tokens.length === 0 ? (
				<p className="mb-4 text-muted-foreground text-sm">
					{m.security_tokens_empty()}
				</p>
			) : null}

			<form onSubmit={create} className="flex items-end gap-3">
				<Input
					aria-label={m.security_token_name()}
					placeholder={m.security_token_name()}
					className="w-64"
					value={name}
					onChange={(e) => setName(e.target.value)}
				/>
				<Button type="submit" size="sm" disabled={busy}>
					{m.security_token_create()}
				</Button>
			</form>
		</Card>
	);
}
