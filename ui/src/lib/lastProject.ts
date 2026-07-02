// Remembers the most recently visited project so the sidebar can keep showing
// that project's sub-nav even on non-project routes (e.g. /settings, /dashboard)
// instead of collapsing the moment you navigate away.
const KEY = "gbt:last-project";

export interface LastProject {
	id: string;
	name: string;
}

export function getLastProject(): LastProject | null {
	try {
		const v = localStorage.getItem(KEY);
		if (!v) return null;
		const p = JSON.parse(v) as Partial<LastProject>;
		return p?.id ? { id: p.id, name: p.name ?? p.id } : null;
	} catch {
		return null;
	}
}

export function setLastProject(p: LastProject): void {
	try {
		localStorage.setItem(KEY, JSON.stringify(p));
	} catch {
		// ignore (private mode / quota)
	}
}

export function clearLastProject(): void {
	try {
		localStorage.removeItem(KEY);
	} catch {
		// ignore
	}
}
