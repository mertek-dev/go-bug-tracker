import { create } from "zustand";

// Shared state for the left app-navigation sidebar. AppShell renders the sidebar
// off it; the page Breadcrumbs host the open/expand trigger (so no separate top
// bar is needed). The desktop collapsed choice persists; the mobile Drawer always
// starts closed.
const KEY = "app-nav-collapsed";

function storedCollapsed(): boolean {
	try {
		return localStorage.getItem(KEY) === "1";
	} catch {
		return false;
	}
}

interface NavState {
	/** Desktop: the inline column is collapsed to zero width. */
	collapsed: boolean;
	/** Mobile: the off-canvas Drawer is open. */
	mobileOpen: boolean;
	setCollapsed: (v: boolean) => void;
	toggleCollapsed: () => void;
	setMobileOpen: (v: boolean) => void;
}

export const useNav = create<NavState>((set, get) => ({
	collapsed: storedCollapsed(),
	mobileOpen: false,
	setCollapsed: (v) => {
		try {
			localStorage.setItem(KEY, v ? "1" : "0");
		} catch {
			/* private mode / no storage — keep in-memory only */
		}
		set({ collapsed: v });
	},
	toggleCollapsed: () => get().setCollapsed(!get().collapsed),
	setMobileOpen: (v) => set({ mobileOpen: v }),
}));
