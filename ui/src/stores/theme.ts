import { create } from "zustand";

export type Theme = "system" | "light" | "dark";

const KEY = "theme";

function stored(): Theme {
	try {
		const v = localStorage.getItem(KEY);
		if (v === "light" || v === "dark" || v === "system") return v;
	} catch {
		/* ignore */
	}
	return "system";
}

function systemDark(): boolean {
	return (
		typeof window !== "undefined" &&
		window.matchMedia?.("(prefers-color-scheme: dark)").matches !== false
	);
}

/** Resolve a preference to the concrete theme applied to <html data-theme>. */
function resolve(theme: Theme): "light" | "dark" {
	if (theme === "system") return systemDark() ? "dark" : "light";
	return theme;
}

function apply(theme: Theme) {
	document.documentElement.dataset.theme = resolve(theme);
}

interface ThemeState {
	theme: Theme;
	resolved: "light" | "dark";
	setTheme: (theme: Theme) => void;
}

export const useTheme = create<ThemeState>((set) => ({
	theme: stored(),
	resolved: resolve(stored()),
	setTheme: (theme) => {
		try {
			localStorage.setItem(KEY, theme);
		} catch {
			/* ignore */
		}
		apply(theme);
		set({ theme, resolved: resolve(theme) });
	},
}));

// Follow OS changes while the preference is "system".
if (typeof window !== "undefined" && window.matchMedia) {
	window
		.matchMedia("(prefers-color-scheme: dark)")
		.addEventListener("change", () => {
			const { theme } = useTheme.getState();
			if (theme === "system") {
				apply(theme);
				useTheme.setState({ resolved: resolve(theme) });
			}
		});
}
