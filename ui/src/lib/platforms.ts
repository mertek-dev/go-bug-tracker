import {
	SiAndroid,
	SiAngular,
	SiAstro,
	SiDart,
	SiDjango,
	SiDotnet,
	SiElixir,
	SiExpress,
	SiFastapi,
	SiFlask,
	SiFlutter,
	SiGo,
	SiJavascript,
	SiKotlin,
	SiLaravel,
	SiNextdotjs,
	SiNodedotjs,
	SiOpenjdk,
	SiPhp,
	SiPython,
	SiReact,
	SiRuby,
	SiRubyonrails,
	SiRust,
	SiSpring,
	SiSvelte,
	SiSwift,
	SiTypescript,
	SiVuedotjs,
} from "@icons-pack/react-simple-icons";
import { Apple, Code2, type LucideIcon } from "lucide-react";
import type { ComponentType } from "react";

export type PlatformGroup = "frontend" | "backend" | "mobile";

type IconComponent =
	| ComponentType<{ size?: number; className?: string; color?: string }>
	| LucideIcon;

export interface Platform {
	/** Stored as the project's `platform` string. */
	id: string;
	name: string;
	groups: PlatformGroup[];
	popular?: boolean;
	/** Render in the foreground color instead of the brand color (brand is too dark for the dark theme). */
	mono?: boolean;
	Icon: IconComponent;
}

export const PLATFORMS: Platform[] = [
	// Frontend
	{
		id: "javascript",
		name: "JavaScript",
		groups: ["frontend"],
		popular: true,
		Icon: SiJavascript,
	},
	{
		id: "typescript",
		name: "TypeScript",
		groups: ["frontend"],
		popular: true,
		Icon: SiTypescript,
	},
	{
		id: "javascript-react",
		name: "React",
		groups: ["frontend"],
		popular: true,
		Icon: SiReact,
	},
	{
		id: "javascript-nextjs",
		name: "Next.js",
		groups: ["frontend"],
		popular: true,
		mono: true,
		Icon: SiNextdotjs,
	},
	{ id: "javascript-vue", name: "Vue", groups: ["frontend"], Icon: SiVuedotjs },
	{
		id: "javascript-angular",
		name: "Angular",
		groups: ["frontend"],
		mono: true,
		Icon: SiAngular,
	},
	{
		id: "javascript-svelte",
		name: "Svelte",
		groups: ["frontend"],
		Icon: SiSvelte,
	},
	{
		id: "javascript-astro",
		name: "Astro",
		groups: ["frontend"],
		Icon: SiAstro,
	},

	// Backend
	{
		id: "node",
		name: "Node.js",
		groups: ["backend"],
		popular: true,
		Icon: SiNodedotjs,
	},
	{
		id: "node-express",
		name: "Express",
		groups: ["backend"],
		mono: true,
		Icon: SiExpress,
	},
	{
		id: "python",
		name: "Python",
		groups: ["backend"],
		popular: true,
		Icon: SiPython,
	},
	{
		id: "python-django",
		name: "Django",
		groups: ["backend"],
		mono: true,
		Icon: SiDjango,
	},
	{ id: "python-flask", name: "Flask", groups: ["backend"], Icon: SiFlask },
	{
		id: "python-fastapi",
		name: "FastAPI",
		groups: ["backend"],
		Icon: SiFastapi,
	},
	{ id: "go", name: "Go", groups: ["backend"], popular: true, Icon: SiGo },
	{
		id: "java",
		name: "Java",
		groups: ["backend"],
		popular: true,
		mono: true,
		Icon: SiOpenjdk,
	},
	{ id: "java-spring", name: "Spring", groups: ["backend"], Icon: SiSpring },
	{ id: "ruby", name: "Ruby", groups: ["backend"], Icon: SiRuby },
	{ id: "ruby-rails", name: "Rails", groups: ["backend"], Icon: SiRubyonrails },
	{ id: "php", name: "PHP", groups: ["backend"], popular: true, Icon: SiPhp },
	{ id: "php-laravel", name: "Laravel", groups: ["backend"], Icon: SiLaravel },
	{ id: "dotnet", name: ".NET", groups: ["backend"], Icon: SiDotnet },
	{ id: "rust", name: "Rust", groups: ["backend"], mono: true, Icon: SiRust },
	{
		id: "elixir",
		name: "Elixir",
		groups: ["backend"],
		mono: true,
		Icon: SiElixir,
	},

	// Mobile
	{
		id: "apple-ios",
		name: "iOS",
		groups: ["mobile"],
		popular: true,
		mono: true,
		Icon: Apple,
	},
	{ id: "apple-swift", name: "Swift", groups: ["mobile"], Icon: SiSwift },
	{
		id: "android",
		name: "Android",
		groups: ["mobile"],
		popular: true,
		Icon: SiAndroid,
	},
	{ id: "android-kotlin", name: "Kotlin", groups: ["mobile"], Icon: SiKotlin },
	{
		id: "flutter",
		name: "Flutter",
		groups: ["mobile"],
		popular: true,
		Icon: SiFlutter,
	},
	{ id: "dart", name: "Dart", groups: ["mobile"], Icon: SiDart },
	{
		id: "react-native",
		name: "React Native",
		groups: ["mobile"],
		Icon: SiReact,
	},

	// Catch-all
	{ id: "other", name: "Other", groups: [], mono: true, Icon: Code2 },
];

export const PLATFORM_TABS = [
	{ key: "popular", label: "Popular" },
	{ key: "frontend", label: "Frontend" },
	{ key: "backend", label: "Backend" },
	{ key: "mobile", label: "Mobile" },
	{ key: "all", label: "All" },
] as const;

export type PlatformTab = (typeof PLATFORM_TABS)[number]["key"];

export function platformsForTab(tab: PlatformTab): Platform[] {
	if (tab === "all") return PLATFORMS;
	if (tab === "popular") return PLATFORMS.filter((p) => p.popular);
	return PLATFORMS.filter((p) => p.groups.includes(tab));
}

export function findPlatform(id: string): Platform | undefined {
	return PLATFORMS.find((p) => p.id === id);
}

// SDK platform-string base → a PLATFORMS id, for bases that don't match directly.
const EVENT_PLATFORM_ALIASES: Record<string, string> = {
	csharp: "dotnet",
	cocoa: "apple-ios",
	apple: "apple-ios",
	objc: "apple-ios",
	swift: "apple-swift",
	kotlin: "android-kotlin",
};

// findPlatformByEvent resolves an event's raw `platform` string to a Platform,
// always returning at least the "Other" catch-all. It first tries the full
// framework id ("javascript.react" → "javascript-react" → React icon), then
// falls back to the base language ("javascript" → JavaScript icon).
export function findPlatformByEvent(platform: string): Platform {
	const lower = (platform || "").toLowerCase();
	const full = lower.replace(/[._/]+/g, "-");
	const base = lower.split(/[._/-]/)[0];
	return (
		findPlatform(full) ??
		findPlatform(EVENT_PLATFORM_ALIASES[base] ?? base) ??
		(findPlatform("other") as Platform)
	);
}
