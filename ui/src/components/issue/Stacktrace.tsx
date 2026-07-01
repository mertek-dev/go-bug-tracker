import { ExternalLink } from "lucide-react";
import { Badge } from "#/components/ui/badge";
import { Tooltip } from "#/components/ui/tooltip";
import type { CodeMapping, SentryException } from "#/lib/api";
import { cn } from "#/lib/cn";
import { repoFrameUrl } from "#/lib/codemap";
import { CodeLine } from "#/lib/highlight";
import { m } from "#/translate/messages.js";

// formatVar renders a captured local-variable value: strings as-is, everything
// else as compact JSON.
function formatVar(v: unknown): string {
	if (typeof v === "string") return v;
	try {
		return JSON.stringify(v);
	} catch {
		return String(v);
	}
}

// Renders an exception chain with stack frames. Frames are shown crashing-first
// (most recent call first); in-app frames are emphasized, system frames dimmed.
export function Stacktrace({
	exceptions,
	codeMapping,
}: {
	exceptions: SentryException[];
	codeMapping?: CodeMapping;
}) {
	return (
		<div className="space-y-5">
			{exceptions.map((ex) => {
				const frames = (ex.stacktrace?.frames ?? []).slice().reverse();
				const anyResolved = frames.some((f) => f.resolved);
				return (
					<div key={`${ex.type ?? "ex"}:${ex.value ?? ""}`}>
						<div className="flex items-center gap-2 font-mono text-sm">
							<span className="font-medium text-error">
								{ex.type ?? "Error"}
							</span>
							{ex.value ? (
								<span className="text-muted-foreground">: {ex.value}</span>
							) : null}
							{anyResolved ? (
								<Badge className="border-transparent bg-primary/10 font-sans text-[10px] text-primary">
									{m.issue_source_mapped()}
								</Badge>
							) : null}
						</div>
						{frames.length > 0 ? (
							<ul className="mt-2 overflow-hidden rounded-md border border-border">
								{frames.map((f) => {
									const inApp = f.in_app ?? false;
									const loc = f.filename || f.module || "<unknown>";
									const pre = f.pre_context ?? [];
									const post = f.post_context ?? [];
									const repoUrl = repoFrameUrl(
										codeMapping,
										f.filename || f.abs_path,
										f.lineno ?? undefined,
									);
									// context_line sits at f.lineno; pre/post are the surrounding lines.
									const preStart =
										f.lineno != null ? f.lineno - pre.length : undefined;
									return (
										<li
											key={`${loc}:${f.lineno ?? 0}:${f.function ?? ""}`}
											className={cn(
												"border-border border-b px-3 py-2 font-mono text-xs last:border-b-0",
												inApp ? "bg-background" : "bg-card",
											)}
										>
											<div className="flex flex-wrap items-baseline gap-x-2">
												<span
													className={
														inApp ? "text-foreground" : "text-muted-foreground"
													}
												>
													{loc}
												</span>
												{f.lineno ? (
													<span className="text-muted-foreground">
														:{f.lineno}
														{f.colno ? `:${f.colno}` : ""}
													</span>
												) : null}
												{f.function ? (
													<span className="text-primary">in {f.function}</span>
												) : null}
												{f.resolved ? (
													<Tooltip content={m.issue_source_mapped()}>
														<span className="text-[10px] text-primary">●</span>
													</Tooltip>
												) : null}
												{repoUrl ? (
													<Tooltip content={m.frame_open_repo()}>
														<a
															href={repoUrl}
															target="_blank"
															rel="noreferrer"
															aria-label={m.frame_open_repo()}
															className="ml-auto shrink-0 cursor-pointer text-muted-foreground hover:text-primary"
														>
															<ExternalLink className="size-3.5" />
														</a>
													</Tooltip>
												) : null}
											</div>
											{f.context_line || pre.length > 0 ? (
												<div className="mt-1.5 overflow-x-auto rounded-sm bg-background/60 py-1 text-xs leading-relaxed">
													{pre.map((l, i) => (
														<CodeLine
															// biome-ignore lint/suspicious/noArrayIndexKey: source lines aren't unique; line position is the identity
															key={`pre-${i}`}
															line={l}
															lineNumber={
																preStart !== undefined
																	? preStart + i
																	: undefined
															}
															className="px-3 opacity-65"
														/>
													))}
													{f.context_line ? (
														<CodeLine
															line={f.context_line}
															lineNumber={f.lineno ?? undefined}
															className="border-error border-l-2 bg-error/10 px-[calc(0.75rem-2px)]"
														/>
													) : null}
													{post.map((l, i) => (
														<CodeLine
															// biome-ignore lint/suspicious/noArrayIndexKey: source lines aren't unique; line position is the identity
															key={`post-${i}`}
															line={l}
															lineNumber={
																f.lineno != null ? f.lineno + 1 + i : undefined
															}
															className="px-3 opacity-65"
														/>
													))}
												</div>
											) : null}
											{f.vars && Object.keys(f.vars).length > 0 ? (
												<details className="mt-1.5">
													<summary className="cursor-pointer text-muted-foreground hover:text-foreground">
														{m.frame_vars({
															count: Object.keys(f.vars).length,
														})}
													</summary>
													<dl className="mt-1 space-y-0.5 rounded-sm bg-background/60 p-2">
														{Object.entries(f.vars).map(([k, v]) => (
															<div key={k} className="flex gap-2">
																<dt className="shrink-0 text-primary">{k}</dt>
																<dd className="min-w-0 flex-1 break-all text-foreground/90">
																	{formatVar(v)}
																</dd>
															</div>
														))}
													</dl>
												</details>
											) : null}
										</li>
									);
								})}
							</ul>
						) : null}
					</div>
				);
			})}
		</div>
	);
}
