// The app mascot: a crawling Go-blue gopher wearing a red ladybug shell. Served
// as a static asset from ui/public (same-origin), so a plain <img> works under
// the strict CSP. Decorative by default (alt="") since a wordmark usually sits
// beside it; pass a label where it stands alone.
export function Logo({
	className,
	label = "",
}: {
	className?: string;
	label?: string;
}) {
	return (
		<img
			src="/favicon-192.png"
			alt={label}
			width={192}
			height={192}
			draggable={false}
			className={className}
		/>
	);
}
