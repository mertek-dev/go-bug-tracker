import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { AuthLayout } from "#/components/AuthLayout";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { ApiError } from "#/lib/api";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/setup")({ component: SetupPage });

function SetupPage() {
	const navigate = useNavigate();
	const user = useAuth((s) => s.user);
	const needsSetup = useAuth((s) => s.needsSetup);
	const setup = useAuth((s) => s.setup);

	useEffect(() => {
		if (user) navigate({ to: "/projects" });
		else if (!needsSetup) navigate({ to: "/login" });
	}, [user, needsSetup, navigate]);

	const [displayName, setDisplayName] = useState("");
	const [email, setEmail] = useState("");
	const [password, setPassword] = useState("");
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			await setup({ display_name: displayName, email, password });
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
		<AuthLayout title={m.setup_title()} subtitle={m.setup_subtitle()}>
			<form onSubmit={onSubmit} className="space-y-4">
				<Field id="displayName" label={m.setup_displayname_label()}>
					<Input
						id="displayName"
						value={displayName}
						onChange={(e) => setDisplayName(e.target.value)}
						autoComplete="name"
					/>
				</Field>
				<Field id="email" label={m.setup_email_label()}>
					<Input
						id="email"
						type="email"
						required
						value={email}
						onChange={(e) => setEmail(e.target.value)}
						autoComplete="email"
					/>
				</Field>
				<Field
					id="password"
					label={m.setup_password_label()}
					hint={m.setup_password_hint()}
				>
					<Input
						id="password"
						type="password"
						required
						minLength={8}
						value={password}
						onChange={(e) => setPassword(e.target.value)}
						autoComplete="new-password"
					/>
				</Field>
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<Button type="submit" className="w-full" disabled={busy}>
					{m.setup_submit()}
				</Button>
			</form>
		</AuthLayout>
	);
}
