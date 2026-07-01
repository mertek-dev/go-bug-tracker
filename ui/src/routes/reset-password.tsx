import { createFileRoute, Link } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { AuthLayout } from "#/components/AuthLayout";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { ApiError, api } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/reset-password")({
	validateSearch: (search: Record<string, unknown>) => ({
		token: typeof search.token === "string" ? search.token : "",
	}),
	component: ResetPasswordPage,
});

type Phase = "checking" | "valid" | "invalid" | "done";

function ResetPasswordPage() {
	const { token } = Route.useSearch();
	const [phase, setPhase] = useState<Phase>("checking");
	const [password, setPassword] = useState("");
	const [confirm, setConfirm] = useState("");
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	// Validate the link on load so an expired/bad token is surfaced up front.
	useEffect(() => {
		if (!token) {
			setPhase("invalid");
			return;
		}
		let active = true;
		api
			.checkResetToken(token)
			.then(() => active && setPhase("valid"))
			.catch(() => active && setPhase("invalid"));
		return () => {
			active = false;
		};
	}, [token]);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setError("");
		if (password !== confirm) {
			setError(m.reset_mismatch());
			return;
		}
		setBusy(true);
		try {
			await api.resetPassword(token, password);
			setPhase("done");
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	if (phase === "checking") {
		return (
			<AuthLayout title={m.reset_title()}>
				<p className="text-center text-muted-foreground text-sm">
					{m.reset_checking()}
				</p>
			</AuthLayout>
		);
	}

	if (phase === "invalid") {
		return (
			<AuthLayout
				title={m.reset_invalid_title()}
				subtitle={m.reset_invalid_desc()}
			>
				<div className="flex flex-col gap-2 text-center">
					<Link
						to="/forgot-password"
						className="text-primary text-sm underline-offset-4 hover:underline"
					>
						{m.reset_request_new()}
					</Link>
					<Link
						to="/login"
						className="text-muted-foreground text-sm underline-offset-4 hover:underline"
					>
						{m.forgot_back_to_login()}
					</Link>
				</div>
			</AuthLayout>
		);
	}

	if (phase === "done") {
		return (
			<AuthLayout title={m.reset_title()} subtitle={m.reset_success()}>
				<div className="text-center">
					<Link
						to="/login"
						className="text-primary text-sm underline-offset-4 hover:underline"
					>
						{m.forgot_back_to_login()}
					</Link>
				</div>
			</AuthLayout>
		);
	}

	return (
		<AuthLayout title={m.reset_title()} subtitle={m.reset_subtitle()}>
			<form onSubmit={onSubmit} className="flex flex-col gap-5">
				<Field
					id="password"
					label={m.reset_password_label()}
					hint={m.reset_password_hint()}
				>
					<Input
						id="password"
						type="password"
						required
						minLength={8}
						value={password}
						onChange={(e) => setPassword(e.target.value)}
						autoComplete="new-password"
						autoFocus
					/>
				</Field>
				<Field id="confirm" label={m.reset_confirm_label()}>
					<Input
						id="confirm"
						type="password"
						required
						value={confirm}
						onChange={(e) => setConfirm(e.target.value)}
						autoComplete="new-password"
					/>
				</Field>
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<Button type="submit" className="w-full" disabled={busy}>
					{m.reset_submit()}
				</Button>
			</form>
		</AuthLayout>
	);
}
