import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { AuthLayout } from "#/components/AuthLayout";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api } from "#/lib/api";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/accept-invite")({
	validateSearch: (search: Record<string, unknown>) => ({
		token: typeof search.token === "string" ? search.token : "",
	}),
	component: AcceptInvitePage,
});

function AcceptInvitePage() {
	const { token } = Route.useSearch();
	const navigate = useNavigate();
	const setUser = useAuth((s) => s.setUser);

	const [email, setEmail] = useState<string | null>(null);
	const [invalid, setInvalid] = useState(false);
	const [displayName, setDisplayName] = useState("");
	const [password, setPassword] = useState("");
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	useEffect(() => {
		if (!token) {
			setInvalid(true);
			return;
		}
		api
			.getInvite(token)
			.then((inv) => setEmail(inv.email))
			.catch(() => setInvalid(true));
	}, [token]);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			const user = await api.acceptInvite(token, {
				display_name: displayName,
				password,
			});
			setUser(user);
			navigate({ to: "/projects" });
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	if (invalid) {
		return (
			<AuthLayout title={m.accept_title()}>
				<p className="text-error text-sm">{m.accept_invalid()}</p>
			</AuthLayout>
		);
	}
	if (email === null) return <FullscreenSpinner />;

	return (
		<AuthLayout title={m.accept_title()} subtitle={m.accept_subtitle()}>
			<form onSubmit={onSubmit} className="space-y-4">
				<Field id="invite_email" label={m.settings_email()}>
					<Input id="invite_email" type="email" value={email} disabled />
				</Field>
				<Field id="display_name" label={m.accept_display_name()}>
					<Input
						id="display_name"
						required
						value={displayName}
						onChange={(e) => setDisplayName(e.target.value)}
						autoFocus
					/>
				</Field>
				<Field id="password" label={m.accept_password()}>
					<Input
						id="password"
						type="password"
						required
						value={password}
						onChange={(e) => setPassword(e.target.value)}
						autoComplete="new-password"
					/>
				</Field>
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<Button type="submit" className="w-full" disabled={busy}>
					{m.accept_submit()}
				</Button>
			</form>
		</AuthLayout>
	);
}
