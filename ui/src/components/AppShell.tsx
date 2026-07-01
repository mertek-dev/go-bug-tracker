import type { ReactNode } from "react";
import { AppSidebar } from "#/components/AppSidebar";
import { SiteHeader } from "#/components/SiteHeader";
import { SidebarInset, SidebarProvider } from "#/components/ui/sidebar";

// App chrome, on the shadcn Sidebar (dashboard-01 shape): a collapsible icon-rail
// sidebar (off-canvas Sheet on mobile) + an inset content area whose slim
// SiteHeader carries the sidebar toggle and the page breadcrumb trail.
export function AppShell({ children }: { children: ReactNode }) {
	return (
		<SidebarProvider>
			<AppSidebar />
			<SidebarInset>
				<SiteHeader />
				<div className="min-w-0 flex-1">{children}</div>
			</SidebarInset>
		</SidebarProvider>
	);
}
