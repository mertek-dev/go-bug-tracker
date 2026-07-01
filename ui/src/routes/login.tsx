import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { AuthLayout } from "#/components/AuthLayout";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Label } from "#/components/ui/label";
import { ApiError } from "#/lib/api";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/login")({ component: LoginPage });

function LoginPage() {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const needsSetup = useAuth((s) => s.needsSetup);
	const login = useAuth((s) => s.login);

	useEffect(() => {
		if (user) navigate({ to: "/projects" });
		else if (needsSetup) navigate({ to: "/setup" });
	}, [user, needsSetup, navigate]);

	const [email, setEmail] = useState("");
	const [password, setPassword] = useState("");
	const [totpCode, setTotpCode] = useState("");
	const [needsTotp, setNeedsTotp] = useState(false);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			await login(email, password, totpCode || undefined);
			navigate({ to: "/projects" });
		} catch (err) {
			if (err instanceof ApiError && err.code === "totp_required") {
				setNeedsTotp(true);
				setError("");
			} else if (err instanceof ApiError && err.code === "invalid_totp") {
				setNeedsTotp(true);
				setError(err.message);
			} else {
				setError(
					err instanceof ApiError ? err.message : m.common_error_generic(),
				);
			}
		} finally {
			setBusy(false);
		}
	}

	return (
		<AuthLayout title={m.login_title()} subtitle={m.login_subtitle()}>
			<form onSubmit={onSubmit} className="flex flex-col gap-5">
				<Field id="email" label={m.login_email_label()}>
					<Input
						id="email"
						type="email"
						required
						value={email}
						onChange={(e) => setEmail(e.target.value)}
						autoComplete="email"
						autoFocus
					/>
				</Field>
				<div className="flex flex-col gap-1.5">
					<div className="flex items-center">
						<Label htmlFor="password">{m.login_password_label()}</Label>
						<Link
							to="/forgot-password"
							className="ml-auto text-muted-foreground text-sm underline-offset-4 hover:underline"
							tabIndex={-1}
						>
							{m.login_forgot_password()}
						</Link>
					</div>
					<Input
						id="password"
						type="password"
						required
						value={password}
						onChange={(e) => setPassword(e.target.value)}
						autoComplete="current-password"
					/>
				</div>
				{needsTotp ? (
					<Field id="totp_code" label={m.login_totp_label()}>
						<Input
							id="totp_code"
							inputMode="numeric"
							autoComplete="one-time-code"
							required
							value={totpCode}
							onChange={(e) => setTotpCode(e.target.value)}
							autoFocus
						/>
					</Field>
				) : null}
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<Button type="submit" className="w-full" disabled={busy}>
					{m.login_submit()}
				</Button>
			</form>
		</AuthLayout>
	);
}
