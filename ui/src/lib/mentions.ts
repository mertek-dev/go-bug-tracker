// Mention parsing shared by the comment box. Mirrors the server's regex so what
// the user sees highlighted is what the backend resolves.

const MENTION_RE = /@([A-Za-z0-9._+-]+(?:@[A-Za-z0-9.-]+)?)/g;

export interface Segment {
	text: string;
	mention: boolean;
}

// splitMentions breaks a comment body into plain + @mention segments for rendering.
export function splitMentions(body: string): Segment[] {
	const out: Segment[] = [];
	let last = 0;
	MENTION_RE.lastIndex = 0;
	for (
		let match = MENTION_RE.exec(body);
		match !== null;
		match = MENTION_RE.exec(body)
	) {
		if (match.index > last)
			out.push({ text: body.slice(last, match.index), mention: false });
		out.push({ text: match[0], mention: true });
		last = match.index + match[0].length;
	}
	if (last < body.length) out.push({ text: body.slice(last), mention: false });
	return out;
}

// mentionHandle is the token inserted for a chosen user: the email local-part
// (the server resolves it case-insensitively), or the display name without
// spaces when there's no email.
export function mentionHandle(email: string, displayName: string): string {
	const local = email.split("@")[0];
	if (local) return local;
	return (displayName || "").replace(/\s+/g, "");
}
