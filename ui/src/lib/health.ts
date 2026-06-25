// Release-health formatting shared by the releases list + detail pages.

// crashFreeColor maps a crash-free percentage to a Tailwind text color token:
// green ≥99%, amber ≥95%, red below.
export function crashFreeColor(pct: number): string {
	if (pct >= 99) return "text-success";
	if (pct >= 95) return "text-warning";
	return "text-error";
}

// formatPercent renders a percentage with no decimals when it's a clean 100/0,
// otherwise two decimals (so 99.97% crash-free reads precisely).
export function formatPercent(pct: number): string {
	return `${pct.toFixed(pct >= 99.95 || pct === 0 ? 0 : 2)}%`;
}
