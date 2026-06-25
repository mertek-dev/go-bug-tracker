// slugify produces a clean, canonical URL slug — lowercase, non-alphanumeric
// runs collapsed to single dashes, leading/trailing dashes trimmed. Mirrors the
// server's slugify (internal/projects). Use for the final value (blur/submit).
export function slugify(s: string): string {
	return s
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, "-")
		.replace(/^-+|-+$/g, "");
}

// slugifyInput is the as-you-type variant: same normalization but it keeps a
// single trailing dash so the user can type a word separator before the next
// word (a full trim each keystroke would eat it). Apply slugify() on blur to
// drop any trailing dash.
export function slugifyInput(s: string): string {
	return s
		.toLowerCase()
		.replace(/[^a-z0-9-]+/g, "-") // spaces + invalid chars → dash
		.replace(/-{2,}/g, "-") // collapse repeated dashes
		.replace(/^-+/, ""); // strip leading dashes (keep one trailing)
}
