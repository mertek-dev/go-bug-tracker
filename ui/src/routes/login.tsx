import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { AuthLayout } from "#/components/AuthLayout";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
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
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			await login(email, password);
			navigate({ to: "/projects" });
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	return (
		<AuthLayout title={m.login_title()} subtitle={m.login_subtitle()}>
			<form onSubmit={onSubmit} className="space-y-4">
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
				<Field id="password" label={m.login_password_label()}>
					<Input
						id="password"
						type="password"
						required
						value={password}
						onChange={(e) => setPassword(e.target.value)}
						autoComplete="current-password"
					/>
				</Field>
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<Button type="submit" className="w-full" disabled={busy}>
					{m.login_submit()}
				</Button>
			</form>
		</AuthLayout>
	);
}
