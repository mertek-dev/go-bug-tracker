import { create } from "zustand";
import { ApiError, api, type User } from "#/lib/api";

type Status = "loading" | "ready";

interface AuthState {
	status: Status;
	user: User | null;
	needsSetup: boolean;
	/** Load setup-status + current user once on app start. */
	bootstrap: () => Promise<void>;
	login: (email: string, password: string, totpCode?: string) => Promise<void>;
	setup: (input: {
		email: string;
		password: string;
		display_name?: string;
	}) => Promise<void>;
	logout: () => Promise<void>;
	/** Replace the current user after a profile edit. */
	setUser: (user: User) => void;
}

export const useAuth = create<AuthState>((set) => ({
	status: "loading",
	user: null,
	needsSetup: false,

	bootstrap: async () => {
		try {
			const { needs_setup } = await api.setupStatus();
			let user: User | null = null;
			if (!needs_setup) {
				try {
					user = await api.me();
				} catch (e) {
					if (!(e instanceof ApiError && e.status === 401)) throw e;
				}
			}
			set({ status: "ready", needsSetup: needs_setup, user });
		} catch {
			// Network/unexpected error: become ready with defaults so pages can show an error.
			set({ status: "ready" });
		}
	},

	login: async (email, password, totpCode) => {
		const user = await api.login({ email, password, totp_code: totpCode });
		set({ user, needsSetup: false });
	},

	setup: async (input) => {
		const user = await api.setup(input);
		set({ user, needsSetup: false });
	},

	logout: async () => {
		await api.logout();
		set({ user: null });
	},

	setUser: (user) => set({ user }),
}));
