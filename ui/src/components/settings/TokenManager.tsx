import { Check, Copy, Plus } from "lucide-react";
import { type FormEvent, useEffect, useState } from "react";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Checkbox } from "#/components/ui/checkbox";
import {
	Dialog,
	DialogClose,
	DialogContent,
	DialogFooter,
	DialogHeader,
	DialogTrigger,
} from "#/components/ui/dialog";
import { Input } from "#/components/ui/input";
import { Label } from "#/components/ui/label";
import type { ApiToken } from "#/lib/api";
import { relativeTime } from "#/lib/time";
import { DEFAULT_SCOPES, SCOPE_GROUPS } from "#/lib/tokenScopes";
import { m } from "#/translate/messages.js";

type Created = ApiToken & { token: string };

/**
 * Shared token-management panel used by both the Personal and Organization
 * token pages: create (a dialog form with a name + permission scopes; the raw
 * value is shown once), list (name + scopes + created/last-used), and revoke.
 * The two pages differ only by the CRUD functions passed in.
 */
export function TokenManager({
	title,
	description,
	emptyLabel,
	list,
	create,
	revoke,
}: {
	title: string;
	description: string;
	emptyLabel: string;
	list: () => Promise<ApiToken[]>;
	create: (name: string, scopes: string[]) => Promise<Created>;
	revoke: (id: string) => Promise<void>;
}) {
	const [tokens, setTokens] = useState<ApiToken[] | null>(null);
	const [busy, setBusy] = useState(false);
	const [fresh, setFresh] = useState("");
	const [copied, setCopied] = useState(false);

	async function reload() {
		setTokens((await list()) ?? []);
	}

	// biome-ignore lint/correctness/useExhaustiveDependencies: load once on mount
	useEffect(() => {
		reload().catch(() => setTokens([]));
	}, []);

	async function onCreate(name: string, scopes: string[]) {
		setBusy(true);
		try {
			const t = await create(name.trim() || "token", scopes);
			setFresh(t.token);
			setCopied(false);
			await reload();
		} finally {
			setBusy(false);
		}
	}

	async function onRevoke(id: string) {
		setBusy(true);
		try {
			await revoke(id);
			await reload();
		} finally {
			setBusy(false);
		}
	}

	async function copy() {
		try {
			await navigator.clipboard.writeText(fresh);
			setCopied(true);
		} catch {
			/* clipboard blocked — the value stays visible to copy manually */
		}
	}

	return (
		<Card className="max-w-2xl p-5">
			<div className="flex items-start justify-between gap-4">
				<div className="min-w-0">
					<h2 className="font-medium">{title}</h2>
					<p className="mt-0.5 text-muted-foreground text-sm">{description}</p>
				</div>
				<CreateTokenDialog busy={busy} onCreate={onCreate} />
			</div>

			{fresh ? (
				<div className="mt-4 rounded-md border border-border bg-muted/40 p-3">
					<p className="mb-2 text-muted-foreground text-xs">
						{m.security_token_new_desc()}
					</p>
					<div className="flex items-center gap-2">
						<code className="min-w-0 flex-1 break-all font-mono text-foreground text-xs">
							{fresh}
						</code>
						<Button
							type="button"
							variant="outline"
							size="sm"
							onClick={copy}
							className="shrink-0"
						>
							{copied ? (
								<Check className="size-4" />
							) : (
								<Copy className="size-4" />
							)}
							{copied ? m.token_copied() : m.token_copy()}
						</Button>
					</div>
				</div>
			) : null}

			<div className="mt-4">
				{tokens && tokens.length > 0 ? (
					<ul className="divide-y divide-border">
						{tokens.map((t) => (
							<li key={t.id} className="flex items-start gap-3 py-3">
								<div className="min-w-0 flex-1">
									<div className="truncate text-sm">{t.name}</div>
									<div className="mt-1 flex flex-wrap gap-1">
										{t.scopes.length > 0 ? (
											t.scopes.map((sc) => (
												<Badge
													key={sc}
													variant="secondary"
													className="font-mono text-[11px]"
												>
													{sc}
												</Badge>
											))
										) : (
											<Badge variant="outline" className="text-[11px]">
												{m.token_full_access()}
											</Badge>
										)}
									</div>
									<div className="mt-1 text-muted-foreground text-xs">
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
									onClick={() => onRevoke(t.id)}
								>
									{m.security_token_revoke()}
								</Button>
							</li>
						))}
					</ul>
				) : tokens && tokens.length === 0 ? (
					<p className="text-muted-foreground text-sm">{emptyLabel}</p>
				) : null}
			</div>
		</Card>
	);
}

/**
 * Modal create form: token name + a grouped set of permission scopes. Submits
 * only when at least one scope is selected. Closes itself on success.
 */
function CreateTokenDialog({
	busy,
	onCreate,
}: {
	busy: boolean;
	onCreate: (name: string, scopes: string[]) => Promise<void>;
}) {
	const [open, setOpen] = useState(false);
	const [name, setName] = useState("");
	const [scopes, setScopes] = useState<string[]>(DEFAULT_SCOPES);

	function reset() {
		setName("");
		setScopes(DEFAULT_SCOPES);
	}

	function toggle(value: string, on: boolean) {
		setScopes((prev) =>
			on ? [...prev, value] : prev.filter((s) => s !== value),
		);
	}

	async function submit(e: FormEvent) {
		e.preventDefault();
		if (scopes.length === 0) return;
		await onCreate(name, scopes);
		reset();
		setOpen(false);
	}

	return (
		<Dialog
			open={open}
			onOpenChange={(o) => {
				setOpen(o);
				if (!o) reset();
			}}
		>
			<DialogTrigger asChild>
				<Button size="sm" className="shrink-0">
					<Plus className="size-4" />
					{m.token_create_button()}
				</Button>
			</DialogTrigger>
			<DialogContent className="max-w-md">
				<DialogHeader
					title={m.token_create_title()}
					description={m.token_create_desc()}
				/>
				<form onSubmit={submit}>
					<div className="flex flex-col gap-1.5">
						<Label htmlFor="token-name">{m.security_token_name()}</Label>
						<Input
							id="token-name"
							placeholder={m.token_name_placeholder()}
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
					</div>

					<div className="mt-4">
						<div className="mb-1 font-medium text-sm">
							{m.token_scopes_label()}
						</div>
						<p className="mb-2 text-muted-foreground text-xs">
							{m.token_scopes_hint()}
						</p>
						<div className="max-h-72 overflow-y-auto rounded-md border border-border">
							{SCOPE_GROUPS.map((group) => (
								<fieldset key={group.heading()} className="p-3">
									<legend className="mb-1.5 font-medium text-muted-foreground text-xs uppercase tracking-wide">
										{group.heading()}
									</legend>
									<div className="flex flex-col gap-2">
										{group.scopes.map((sc) => {
											const id = `scope-${sc.value}`;
											const checked = scopes.includes(sc.value);
											return (
												<label
													key={sc.value}
													htmlFor={id}
													className="flex cursor-pointer flex-col gap-0.5"
												>
													<span className="flex items-center gap-2.5">
														<Checkbox
															id={id}
															checked={checked}
															onCheckedChange={(v) =>
																toggle(sc.value, v === true)
															}
														/>
														<code className="font-mono text-foreground text-xs">
															{sc.value}
														</code>
													</span>
													<span className="pl-[1.625rem] text-muted-foreground text-xs">
														{sc.desc()}
													</span>
												</label>
											);
										})}
									</div>
								</fieldset>
							))}
						</div>
					</div>

					<DialogFooter>
						<DialogClose asChild>
							<Button type="button" variant="ghost" size="sm">
								{m.common_cancel()}
							</Button>
						</DialogClose>
						<Button
							type="submit"
							size="sm"
							disabled={busy || scopes.length === 0}
						>
							{m.security_token_create()}
						</Button>
					</DialogFooter>
				</form>
			</DialogContent>
		</Dialog>
	);
}
