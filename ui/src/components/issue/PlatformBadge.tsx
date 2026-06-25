import { cn } from "#/lib/cn";

// Short label per SDK platform, Sentry-style. The platform string is often
// dotted (e.g. "javascript.react", "node.express") — we match on the prefix.
const LABELS: Record<string, string> = {
	javascript: "JS",
	node: "N",
	python: "PY",
	ruby: "RB",
	php: "PHP",
	java: "JV",
	go: "Go",
	csharp: "C#",
	dotnet: ".N",
	cocoa: "iOS",
	apple: "iOS",
	android: "AND",
	rust: "RS",
	elixir: "EX",
	dart: "DT",
	flutter: "FL",
	kotlin: "KT",
	swift: "SW",
	native: "C",
	perl: "PL",
};

function labelFor(platform: string): string {
	const base = platform.toLowerCase().split(/[.\-_]/)[0];
	return LABELS[base] ?? (base.slice(0, 2).toUpperCase() || "?");
}

/** Compact monogram badge identifying an issue's platform/runtime. */
export function PlatformBadge({
	platform,
	className,
}: {
	platform?: string;
	className?: string;
}) {
	if (!platform) return null;
	return (
		<span
			title={platform}
			className={cn(
				"inline-flex h-4 min-w-4 items-center justify-center rounded-sm bg-elevated px-1 font-medium text-[9px] text-muted leading-none",
				className,
			)}
		>
			{labelFor(platform)}
		</span>
	);
}
