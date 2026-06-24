import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Spinner } from "#/components/ui/spinner";
import { api, type Session } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { useAuth } from "#/stores/auth";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/security")({
	component: SecurityPage,
});

function SecurityPage() {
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
				// Revoking the current device signs you out.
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
		<div className="max-w-2xl">
			<Card className="p-5">
				<h2 className="font-medium">{m.settings_sessions_title()}</h2>
				<p className="mt-0.5 mb-4 text-muted text-sm">
					{m.settings_sessions_desc()}
				</p>

				{sessions === null ? (
					<div className="grid place-items-center py-8">
						<Spinner />
					</div>
				) : sessions.length === 0 ? (
					<p className="text-muted text-sm">{m.settings_sessions_empty()}</p>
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
											<span className="whitespace-nowrap rounded bg-accent-soft px-1.5 py-0.5 text-[10px] text-accent">
												{m.settings_session_current()}
											</span>
										) : null}
									</div>
									<div className="text-muted text-xs">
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
		</div>
	);
}
