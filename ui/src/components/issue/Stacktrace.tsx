import type { SentryException } from "#/lib/api";
import { cn } from "#/lib/cn";

// Renders an exception chain with stack frames. Frames are shown crashing-first
// (most recent call first); in-app frames are emphasized, system frames dimmed.
export function Stacktrace({ exceptions }: { exceptions: SentryException[] }) {
	return (
		<div className="space-y-5">
			{exceptions.map((ex) => {
				const frames = (ex.stacktrace?.frames ?? []).slice().reverse();
				return (
					<div key={`${ex.type ?? "ex"}:${ex.value ?? ""}`}>
						<div className="font-mono text-sm">
							<span className="font-medium text-error">
								{ex.type ?? "Error"}
							</span>
							{ex.value ? (
								<span className="text-muted">: {ex.value}</span>
							) : null}
						</div>
						{frames.length > 0 ? (
							<ul className="mt-2 overflow-hidden rounded-md border border-border">
								{frames.map((f) => {
									const inApp = f.in_app ?? false;
									const loc = f.filename || f.module || "<unknown>";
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
													<span className="text-muted">:{f.lineno}</span>
												) : null}
												{f.function ? (
													<span className="text-accent">in {f.function}</span>
												) : null}
											</div>
											{f.context_line ? (
												<pre className="mt-1 overflow-x-auto text-fg">
													{f.context_line.replace(/\t/g, "  ").trimEnd()}
												</pre>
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
