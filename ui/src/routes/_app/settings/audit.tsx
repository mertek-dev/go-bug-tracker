import { createFileRoute } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { ApiError, type AuditEntry, api } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/audit")({
	component: AuditPage,
});

function AuditPage() {
	const [entries, setEntries] = useState<AuditEntry[] | null>(null);
	const [error, setError] = useState("");

	useEffect(() => {
		let active = true;
		api
			.listAuditLog({ limit: 200 })
			.then((e) => active && setEntries(e ?? []))
			.catch(
				(e) =>
					active &&
					setError(
						e instanceof ApiError ? e.message : m.common_error_network(),
					),
			);
		return () => {
			active = false;
		};
	}, []);

	return (
		<div>
			<h2 className="font-medium">{m.settings_nav_audit()}</h2>
			<p className="mt-1 text-muted-foreground text-sm">{m.audit_desc()}</p>

			{error ? <p className="mt-4 text-error text-sm">{error}</p> : null}
			{entries === null ? (
				<div className="mt-6 grid place-items-center py-10">
					<Spinner />
				</div>
			) : entries.length === 0 ? (
				<p className="mt-4 text-muted-foreground text-sm">{m.audit_empty()}</p>
			) : (
				<Card className="mt-4 divide-y divide-border">
					{entries.map((e) => (
						<div key={e.id} className="flex items-center gap-3 px-3 py-2">
							<code className="w-44 shrink-0 font-mono text-xs text-primary">
								{e.action}
							</code>
							<div className="min-w-0 flex-1 truncate text-sm">
								<span className="text-foreground">{e.actor_email || "—"}</span>
								{e.detail ? (
									<span className="text-muted-foreground"> · {e.detail}</span>
								) : e.target_id ? (
									<span className="text-muted-foreground">
										{" "}
										· {e.target_id}
									</span>
								) : null}
							</div>
							{e.ip ? (
								<span className="hidden shrink-0 font-mono text-muted-foreground text-xs sm:block">
									{e.ip}
								</span>
							) : null}
							<span className="w-20 shrink-0 text-right text-muted-foreground text-xs">
								{relativeTime(e.created_at)}
							</span>
						</div>
					))}
				</Card>
			)}
		</div>
	);
}
