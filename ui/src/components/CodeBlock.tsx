import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { cn } from "#/lib/cn";
import { CodeLine } from "#/lib/highlight";
import { m } from "#/translate/messages.js";

/**
 * CodeBlock renders a multi-line snippet with the shared lightweight syntax
 * highlighter (per line) plus a hover copy button. Dependency-free.
 */
export function CodeBlock({
	code,
	className,
}: {
	code: string;
	className?: string;
}) {
	const [copied, setCopied] = useState(false);
	const lines = code.replace(/\n+$/, "").split("\n");

	async function copy() {
		await navigator.clipboard.writeText(code);
		setCopied(true);
		setTimeout(() => setCopied(false), 1500);
	}

	return (
		<div
			className={cn(
				"group relative rounded-md border border-border bg-background",
				className,
			)}
		>
			<button
				type="button"
				onClick={copy}
				className="absolute top-2 right-2 z-10 inline-flex cursor-pointer items-center gap-1 rounded-sm border border-border bg-accent/80 px-2 py-1 text-[11px] text-muted-foreground opacity-0 backdrop-blur transition-opacity hover:text-foreground focus-visible:opacity-100 group-hover:opacity-100"
			>
				{copied ? (
					<Check className="size-3.5" />
				) : (
					<Copy className="size-3.5" />
				)}
				{copied ? m.common_copied() : m.common_copy()}
			</button>
			<div className="overflow-x-auto p-4 font-mono text-xs leading-relaxed">
				{lines.map((line, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: positional lines in a fixed snippet
					<CodeLine key={i} line={line.length ? line : " "} />
				))}
			</div>
		</div>
	);
}
