import type { LinkProps } from "@tanstack/react-router";
import { create } from "zustand";

export interface Crumb {
	/** Undefined while the label is still loading — the header shows a skeleton. */
	label?: string;
	to?: LinkProps["to"];
	params?: LinkProps["params"];
	/** Render this crumb's label in a monospace font (e.g. a release version). */
	mono?: boolean;
}

// The current page's breadcrumb trail, published by <Breadcrumbs>/<PageHeader>
// and rendered in the app SiteHeader (top bar). Keeping it in a store lets the
// trail live in the shell chrome while pages declare it inline as before.
interface HeaderState {
	crumbs: Crumb[];
	setCrumbs: (c: Crumb[]) => void;
}

export const useHeader = create<HeaderState>((set) => ({
	crumbs: [],
	setCrumbs: (crumbs) => set({ crumbs }),
}));
