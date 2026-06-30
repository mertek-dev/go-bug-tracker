import { Tooltip } from "#/components/ui/tooltip";
import type { SentryException } from "#/lib/api";
import { cn } from "#/lib/cn";
import { CodeLine } from "#/lib/highlight";
import { m } from "#/translate/messages.js";

// Renders an exception chain with stack frames. Frames are shown crashing-first
// (most recent call first); in-app frames are emphasized, system frames dimmed.
export function Stacktrace({ exceptions }: { exceptions: SentryException[] }) {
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
								<span className="text-muted">: {ex.value}</span>
							) : null}
							{anyResolved ? (
								<span className="rounded bg-accent-soft px-1.5 py-0.5 font-sans text-[10px] text-accent">
									{m.issue_source_mapped()}
								</span>
							) : null}
						</div>
						{frames.length > 0 ? (
							<ul className="mt-2 overflow-hidden rounded-md border border-border">
								{frames.map((f) => {
									const inApp = f.in_app ?? false;
									const loc = f.filename || f.module || "<unknown>";
									const pre = f.pre_context ?? [];
									const post = f.post_context ?? [];
									// context_line sits at f.lineno; pre/post are the surrounding lines.
									const preStart =
										f.lineno != null ? f.lineno - pre.length : undefined;
									return (
										<li
											key={`${loc}:${f.lineno ?? 0}:${f.function ?? ""}`}
											className={cn(
												"border-border border-b px-3 py-2 font-mono text-xs last:border-b-0",
												inApp ? "bg-surface" : "bg-bg",
											)}
										>
											<div className="flex flex-wrap items-baseline gap-x-2">
												<span className={inApp ? "text-fg" : "text-muted"}>
													{loc}
												</span>
												{f.lineno ? (
													<span className="text-muted">
														:{f.lineno}
														{f.colno ? `:${f.colno}` : ""}
													</span>
												) : null}
												{f.function ? (
													<span className="text-accent">in {f.function}</span>
												) : null}
												{f.resolved ? (
													<Tooltip content={m.issue_source_mapped()}>
														<span className="text-[10px] text-accent">●</span>
													</Tooltip>
												) : null}
											</div>
											{f.context_line || pre.length > 0 ? (
												<div className="mt-1.5 overflow-x-auto rounded bg-bg/60 py-1 text-xs leading-relaxed">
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
