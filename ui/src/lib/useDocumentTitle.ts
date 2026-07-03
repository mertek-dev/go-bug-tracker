import { useEffect } from "react";
import { clientEnv } from "#/env";

// Sets document.title to "<title> — <context> — <SITE_TITLE>", dropping any
// empty segment (e.g. on non-project pages there's no context, and with no
// title it's just the product name). `context` is typically the project name.
// The product name comes from runtime config (SITE_TITLE), default "Go Bug Tracker".
export function useDocumentTitle(title?: string, context?: string) {
	useEffect(() => {
		document.title = [title, context, clientEnv.siteTitle]
			.filter(Boolean)
			.join(" — ");
	}, [title, context]);
}
