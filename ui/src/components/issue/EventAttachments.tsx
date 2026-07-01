import { Download } from "lucide-react";
import { useEffect, useState } from "react";
import { Card } from "#/components/ui/card";
import { api, attachmentUrl, type EventAttachment } from "#/lib/api";
import { formatBytes } from "#/lib/format";
import { m } from "#/translate/messages.js";

const INLINE = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);

// Attachments for the current event: images render inline (screenshots), other
// files as download links. Hidden when the event has none.
export function EventAttachments({
	projectId,
	eventId,
}: {
	projectId: string;
	eventId: string;
}) {
	const [items, setItems] = useState<EventAttachment[] | null>(null);
	useEffect(() => {
		let active = true;
		api
			.eventAttachments(projectId, eventId)
			.then((d) => active && setItems(d ?? []))
			.catch(() => active && setItems([]));
		return () => {
			active = false;
		};
	}, [projectId, eventId]);

	if (!items || items.length === 0) return null;
	return (
		<section className="mt-6">
			<h2 className="mb-2 font-medium text-sm">{m.issue_attachments()}</h2>
			<div className="grid gap-3 sm:grid-cols-2">
				{items.map((a) => {
					const url = attachmentUrl(projectId, a.id);
					const isImage = INLINE.has(a.content_type);
					return (
						<Card key={a.id} className="overflow-hidden p-3">
							<div className="flex items-center justify-between gap-2">
								<span className="min-w-0 flex-1 truncate font-medium text-xs">
									{a.name}
								</span>
								<a
									href={url}
									download={a.name}
									className="flex shrink-0 cursor-pointer items-center gap-1 text-muted-foreground text-xs hover:text-primary"
								>
									<Download className="size-3.5" />
									{formatBytes(a.size)}
								</a>
							</div>
							{isImage ? (
								<a href={url} target="_blank" rel="noreferrer">
									<img
										src={url}
										alt={a.name}
										className="mt-2 max-h-72 w-full cursor-pointer rounded-sm border border-border object-contain"
									/>
								</a>
							) : null}
						</Card>
					);
				})}
			</div>
		</section>
	);
}
