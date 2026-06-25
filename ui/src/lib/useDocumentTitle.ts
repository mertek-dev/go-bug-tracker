import { useEffect } from "react";

const PRODUCT = "Go Bug Tracker";

// Sets document.title to "<title> — <context> — Go Bug Tracker", dropping any
// empty segment (e.g. on non-project pages there's no context, and with no
// title it's just the product name). `context` is typically the project name.
export function useDocumentTitle(title?: string, context?: string) {
	useEffect(() => {
		document.title = [title, context, PRODUCT].filter(Boolean).join(" — ");
	}, [title, context]);
}
