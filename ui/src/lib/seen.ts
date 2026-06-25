// Lightweight client-side read/unread tracking for issues. We don't track seen
// state server-side yet, so this lives in localStorage, keyed on the issue's
// last_seen timestamp: opening an issue marks it seen at its current last_seen,
// and any newer activity flags it unread again (Sentry-like). Per-browser.

const KEY = "seen-issues";

function load(): Record<string, number> {
	try {
		return JSON.parse(localStorage.getItem(KEY) ?? "{}") ?? {};
	} catch {
		return {};
	}
}

/** Record that an issue has been viewed at its current last_seen time. */
export function markSeen(issueId: string, lastSeen: string): void {
	const map = load();
	map[issueId] = Date.parse(lastSeen) || Date.now();
	try {
		localStorage.setItem(KEY, JSON.stringify(map));
	} catch {
		/* ignore storage quota / disabled storage */
	}
}

/** Unread = never opened, or the issue has newer activity than when last opened. */
export function isUnread(issueId: string, lastSeen: string): boolean {
	const seenAt = load()[issueId];
	if (seenAt === undefined) return true;
	return (Date.parse(lastSeen) || 0) > seenAt;
}
