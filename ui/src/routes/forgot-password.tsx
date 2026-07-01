import { createFileRoute, Link } from "@tanstack/react-router";
import { type FormEvent, useState } from "react";
import { AuthLayout } from "#/components/AuthLayout";
import { Button } from "#/components/ui/button";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { ApiError, api } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/forgot-password")({
	component: ForgotPasswordPage,
});

function ForgotPasswordPage() {
	const [email, setEmail] = useState("");
	const [sent, setSent] = useState(false);
	const [error, setError] = useState("");
	const [busy, setBusy] = useState(false);

	async function onSubmit(e: FormEvent) {
		e.preventDefault();
		setBusy(true);
		setError("");
		try {
			await api.forgotPassword(email);
			setSent(true); // Always succeeds — the server never reveals if the email exists.
		} catch (err) {
			setError(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setBusy(false);
		}
	}

	if (sent) {
		return (
			<AuthLayout title={m.forgot_sent_title()} subtitle={m.forgot_sent_desc()}>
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
		<AuthLayout title={m.forgot_title()} subtitle={m.forgot_subtitle()}>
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
				{error ? <p className="text-error text-sm">{error}</p> : null}
				<Button type="submit" className="w-full" disabled={busy}>
					{m.forgot_submit()}
				</Button>
				<Link
					to="/login"
					className="text-center text-muted-foreground text-sm underline-offset-4 hover:underline"
				>
					{m.forgot_back_to_login()}
				</Link>
			</form>
		</AuthLayout>
	);
}
