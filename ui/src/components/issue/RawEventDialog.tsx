import { Check, Copy, Download } from "lucide-react";
import { useState } from "react";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogHeader,
	DialogTrigger,
} from "#/components/ui/dialog";
import { m } from "#/translate/messages.js";

// RawEventDialog shows the complete raw event payload (the full `data` object as
// stored, after server-side processing like source-map resolution + scrubbing)
// with copy-to-clipboard and download-as-file actions. This is the developer
// escape hatch for everything the structured panels don't surface.
export function RawEventDialog({
	data,
	eventId,
}: {
	data: unknown;
	eventId?: string;
}) {
	const [copied, setCopied] = useState(false);
	const json = JSON.stringify(data ?? null, null, 2);

	async function copy() {
		try {
			await navigator.clipboard.writeText(json);
			setCopied(true);
			setTimeout(() => setCopied(false), 1500);
		} catch {
			// Clipboard may be unavailable (insecure context); ignore.
		}
	}

	function download() {
		const blob = new Blob([json], { type: "application/json" });
		const url = URL.createObjectURL(blob);
		const a = document.createElement("a");
		a.href = url;
		a.download = `event-${eventId || "raw"}.json`;
		document.body.appendChild(a);
		a.click();
		a.remove();
		URL.revokeObjectURL(url);
	}

	return (
		<Dialog>
			<DialogTrigger asChild>
				<Button variant="ghost" size="sm" aria-label={m.issue_raw_json()}>
					{m.issue_json()}
				</Button>
			</DialogTrigger>
			<DialogContent className="max-w-3xl">
				<DialogHeader
					title={m.issue_raw_json()}
					description={eventId ? `event_id ${eventId}` : undefined}
				/>
				<div className="mb-3 flex items-center gap-2">
					<Button variant="secondary" size="sm" onClick={copy}>
						{copied ? (
							<Check className="size-4 text-success" />
						) : (
							<Copy className="size-4" />
						)}
						{copied ? m.common_copied() : m.common_copy()}
					</Button>
					<Button variant="secondary" size="sm" onClick={download}>
						<Download className="size-4" />
						{m.common_download()}
					</Button>
				</div>
				<pre className="max-h-[60vh] overflow-auto rounded-md border border-border bg-background p-3 font-mono text-foreground text-xs leading-relaxed">
					{json}
				</pre>
			</DialogContent>
		</Dialog>
	);
}
