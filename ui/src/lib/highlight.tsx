import { cn } from "#/lib/cn";

// A tiny, dependency-free, language-agnostic syntax highlighter for the short
// source-context lines shown in stack traces. It tokenizes a single line with
// one combined regex covering the constructs common to JS/TS, Python, Go, Ruby,
// PHP, etc. — good enough to make crash context readable, not a full parser.

// Control-flow + declaration keywords across the languages we ingest.
const KEYWORDS = [
	"abstract",
	"and",
	"as",
	"assert",
	"async",
	"await",
	"begin",
	"break",
	"case",
	"catch",
	"chan",
	"class",
	"const",
	"continue",
	"def",
	"defer",
	"del",
	"do",
	"elif",
	"else",
	"end",
	"ensure",
	"enum",
	"except",
	"export",
	"extends",
	"fallthrough",
	"final",
	"finally",
	"for",
	"from",
	"func",
	"function",
	"global",
	"go",
	"goto",
	"if",
	"implements",
	"import",
	"in",
	"instanceof",
	"interface",
	"is",
	"lambda",
	"let",
	"map",
	"module",
	"namespace",
	"new",
	"nonlocal",
	"not",
	"of",
	"or",
	"package",
	"pass",
	"private",
	"protected",
	"public",
	"raise",
	"range",
	"readonly",
	"rescue",
	"return",
	"select",
	"static",
	"struct",
	"switch",
	"then",
	"throw",
	"try",
	"type",
	"typeof",
	"unless",
	"until",
	"use",
	"var",
	"void",
	"while",
	"with",
	"yield",
];

const CONSTANTS = [
	"true",
	"false",
	"null",
	"nil",
	"undefined",
	"None",
	"True",
	"False",
	"this",
	"self",
	"super",
	"NaN",
	"Infinity",
];

const TOKEN = new RegExp(
	[
		"(?<comment>//[^\\n]*|#[^\\n]*|/\\*[^]*?\\*/)",
		"(?<string>\"(?:[^\"\\\\]|\\\\.)*\"|'(?:[^'\\\\]|\\\\.)*'|`(?:[^`\\\\]|\\\\.)*`)",
		"(?<number>\\b0[xX][0-9a-fA-F]+\\b|\\b\\d[\\d_]*(?:\\.\\d+)?(?:[eE][+-]?\\d+)?\\b)",
		`(?<keyword>\\b(?:${KEYWORDS.join("|")})\\b)`,
		`(?<constant>\\b(?:${CONSTANTS.join("|")})\\b)`,
		"(?<func>[A-Za-z_$][\\w$]*(?=\\s*\\())",
		"(?<prop>(?<=\\.)[A-Za-z_$][\\w$]*)",
		"(?<punct>[{}()\\[\\];:,.]|[+\\-*/%=<>!&|^~?@]+)",
	].join("|"),
	"g",
);

const CLASS: Record<string, string> = {
	comment: "text-code-comment italic",
	string: "text-code-string",
	number: "text-code-number",
	constant: "text-code-number",
	keyword: "text-code-keyword",
	func: "text-code-function",
	prop: "text-code-property",
	punct: "text-code-punct",
};

interface Token {
	type: string;
	value: string;
}

function tokenize(line: string): Token[] {
	const out: Token[] = [];
	let last = 0;
	for (const m of line.matchAll(TOKEN)) {
		const i = m.index ?? 0;
		if (i > last) out.push({ type: "plain", value: line.slice(last, i) });
		const g = m.groups ?? {};
		const type = Object.keys(CLASS).find((k) => g[k] !== undefined) ?? "plain";
		out.push({ type, value: m[0] });
		last = i + m[0].length;
	}
	if (last < line.length) out.push({ type: "plain", value: line.slice(last) });
	return out;
}

/**
 * CodeLine renders one line of source with lightweight syntax highlighting.
 * When `lineNumber` is given, a right-aligned line-number gutter is drawn.
 */
export function CodeLine({
	line,
	className,
	lineNumber,
}: {
	line: string;
	className?: string;
	lineNumber?: number;
}) {
	const text = line.replace(/\t/g, "  ");
	return (
		<div className={cn("flex", className)}>
			{lineNumber !== undefined ? (
				<span className="mr-3 min-w-[2.5em] shrink-0 select-none text-right text-muted-foreground/60 tabular">
					{lineNumber}
				</span>
			) : null}
			<span className="whitespace-pre">
				{tokenize(text).map((tok, i) => (
					// biome-ignore lint/suspicious/noArrayIndexKey: tokens are positional within a fixed line
					<span key={i} className={CLASS[tok.type]}>
						{tok.value}
					</span>
				))}
			</span>
		</div>
	);
}
