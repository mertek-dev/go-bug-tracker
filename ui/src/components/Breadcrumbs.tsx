import { useEffect } from "react";
import { type Crumb, useHeader } from "#/stores/header";

export type { Crumb };

// The breadcrumb trail doubles as the page heading, but it now renders in the
// app SiteHeader (top bar) rather than inline. This component simply registers
// the current page's trail with the header store, so pages keep declaring it via
// <Breadcrumbs items={...}/> (or PageHeader) with no change.
export function Breadcrumbs({ items }: { items: Crumb[] }) {
	const json = JSON.stringify(items);
	useEffect(() => {
		useHeader.getState().setCrumbs(JSON.parse(json) as Crumb[]);
	}, [json]);
	return null;
}
