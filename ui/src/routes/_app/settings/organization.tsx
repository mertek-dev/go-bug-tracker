import { createFileRoute } from "@tanstack/react-router";
import { type FormEvent, useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { FullscreenSpinner } from "#/components/ui/spinner";
import { ApiError, api } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/organization")({
	component: OrganizationPage,
});

function OrganizationPage() {
	const [name, setName] = useState<string | null>(null);
	const [retention, setRetention] = useState(0);
	const [busy, setBusy] = useState(false);
	const [msg, setMsg] = useState("");
	const [error, setError] = useState("");

	useEffect(() => {
		api
			.getOrg()
			.then((o) => {
				setName(o.name);
				setRetention(o.default_retention_max_events);
			})
			.catch((e) =>
				setError(e instanceof ApiError ? e.message : m.common_error_network()),
			);
	}, []);

	async function save(e: FormEvent) {
		e.preventDefault();
		if (name === null) return;
		setBusy(true);
		setMsg("");
		setError("");
		try {
			const o = await api.updateOrg({
				name,
				default_retention_max_events: retention,
			});
			setName(o.name);
			setRetention(o.default_retention_max_events);
			setMsg(m.org_saved());
		} catch (e) {
			setError(e instanceof ApiError ? e.message : m.common_error_generic());
		} finally {
			setBusy(false);
		}
	}

	if (name === null) return <FullscreenSpinner />;

	return (
		<div className="max-w-xl">
			<Card className="p-5">
				<h2 className="font-medium">{m.org_title()}</h2>
				<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
					{m.org_desc()}
				</p>
				<form onSubmit={save} className="space-y-4">
					<Field id="org_name" label={m.org_name()}>
						<Input
							id="org_name"
							required
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</Field>
					<Field id="org_retention" label={m.org_default_retention()}>
						<Input
							id="org_retention"
							type="number"
							min={0}
							value={retention}
							onChange={(e) => setRetention(Number(e.target.value))}
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button type="submit" disabled={busy}>
							{m.org_save()}
						</Button>
						{msg ? <span className="text-success text-sm">{msg}</span> : null}
						{error ? <span className="text-error text-sm">{error}</span> : null}
					</div>
				</form>
			</Card>
		</div>
	);
}
