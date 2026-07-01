import { createFileRoute } from "@tanstack/react-router";
import { Monitor, Moon, Sun } from "lucide-react";
import { type FormEvent, useState } from "react";
import { LanguageDropdown } from "#/components/LanguageDropdown";
import { Button } from "#/components/ui/button";
import { Card } from "#/components/ui/card";
import { Field } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { ApiError, api } from "#/lib/api";
import { cn } from "#/lib/cn";
import { useAuth } from "#/stores/auth";
import { type Theme, useTheme } from "#/stores/theme";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/profile")({
	component: ProfilePage,
});

function ProfilePage() {
	const user = useAuth((s) => s.user);
	const setUser = useAuth((s) => s.setUser);

	const [displayName, setDisplayName] = useState(user?.display_name ?? "");
	const [email, setEmail] = useState(user?.email ?? "");
	const [profileBusy, setProfileBusy] = useState(false);
	const [profileMsg, setProfileMsg] = useState("");
	const [profileErr, setProfileErr] = useState("");

	const [current, setCurrent] = useState("");
	const [next, setNext] = useState("");
	const [pwBusy, setPwBusy] = useState(false);
	const [pwMsg, setPwMsg] = useState("");
	const [pwErr, setPwErr] = useState("");

	async function saveProfile(e: FormEvent) {
		e.preventDefault();
		setProfileBusy(true);
		setProfileMsg("");
		setProfileErr("");
		try {
			const updated = await api.updateProfile({
				display_name: displayName,
				email,
			});
			setUser(updated);
			setProfileMsg(m.settings_saved());
		} catch (err) {
			setProfileErr(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setProfileBusy(false);
		}
	}

	async function changePassword(e: FormEvent) {
		e.preventDefault();
		setPwBusy(true);
		setPwMsg("");
		setPwErr("");
		try {
			await api.changePassword({
				current_password: current,
				new_password: next,
			});
			setCurrent("");
			setNext("");
			setPwMsg(m.settings_password_changed());
		} catch (err) {
			setPwErr(
				err instanceof ApiError ? err.message : m.common_error_generic(),
			);
		} finally {
			setPwBusy(false);
		}
	}

	return (
		<div className="max-w-xl space-y-6">
			<AppearanceCard />
			<LanguageCard />

			<Card className="p-5">
				<h2 className="font-medium">{m.settings_profile_title()}</h2>
				<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
					{m.settings_profile_desc()}
				</p>
				<form onSubmit={saveProfile} className="space-y-4">
					<Field id="display_name" label={m.settings_display_name()}>
						<Input
							id="display_name"
							value={displayName}
							onChange={(e) => setDisplayName(e.target.value)}
						/>
					</Field>
					<Field id="email" label={m.settings_email()}>
						<Input
							id="email"
							type="email"
							required
							value={email}
							onChange={(e) => setEmail(e.target.value)}
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button type="submit" disabled={profileBusy}>
							{m.settings_save()}
						</Button>
						{profileMsg ? (
							<span className="text-success text-sm">{profileMsg}</span>
						) : null}
						{profileErr ? (
							<span className="text-error text-sm">{profileErr}</span>
						) : null}
					</div>
				</form>
			</Card>

			<Card className="p-5">
				<h2 className="font-medium">{m.settings_password_title()}</h2>
				<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
					{m.settings_password_desc()}
				</p>
				<form onSubmit={changePassword} className="space-y-4">
					<Field id="current_password" label={m.settings_current_password()}>
						<Input
							id="current_password"
							type="password"
							required
							autoComplete="current-password"
							value={current}
							onChange={(e) => setCurrent(e.target.value)}
						/>
					</Field>
					<Field id="new_password" label={m.settings_new_password()}>
						<Input
							id="new_password"
							type="password"
							required
							autoComplete="new-password"
							value={next}
							onChange={(e) => setNext(e.target.value)}
						/>
					</Field>
					<div className="flex items-center gap-3">
						<Button type="submit" disabled={pwBusy}>
							{m.settings_update_password()}
						</Button>
						{pwMsg ? (
							<span className="text-success text-sm">{pwMsg}</span>
						) : null}
						{pwErr ? <span className="text-error text-sm">{pwErr}</span> : null}
					</div>
				</form>
			</Card>
		</div>
	);
}

function AppearanceCard() {
	const theme = useTheme((s) => s.theme);
	const setTheme = useTheme((s) => s.setTheme);
	const options: {
		value: Theme;
		label: string;
		Icon: typeof Monitor;
	}[] = [
		{ value: "system", label: m.theme_system(), Icon: Monitor },
		{ value: "light", label: m.theme_light(), Icon: Sun },
		{ value: "dark", label: m.theme_dark(), Icon: Moon },
	];
	return (
		<Card className="p-5">
			<h2 className="font-medium">{m.settings_appearance_title()}</h2>
			<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
				{m.settings_appearance_desc()}
			</p>
			<div className="inline-grid grid-cols-3 rounded-md border border-border p-0.5">
				{options.map((o) => (
					<button
						key={o.value}
						type="button"
						aria-pressed={theme === o.value}
						onClick={() => setTheme(o.value)}
						className={cn(
							"flex cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap rounded-sm px-4 py-1.5 font-medium text-sm transition-colors",
							theme === o.value
								? "bg-primary text-primary-foreground"
								: "text-muted-foreground hover:text-foreground",
						)}
					>
						<o.Icon className="size-4 shrink-0" />
						{o.label}
					</button>
				))}
			</div>
		</Card>
	);
}

function LanguageCard() {
	return (
		<Card className="p-5">
			<h2 className="font-medium">{m.settings_language_title()}</h2>
			<p className="mt-0.5 mb-4 text-muted-foreground text-sm">
				{m.settings_language_desc()}
			</p>
			<LanguageDropdown />
		</Card>
	);
}
