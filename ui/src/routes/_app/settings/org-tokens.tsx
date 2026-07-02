import { createFileRoute } from "@tanstack/react-router";
import { TokenManager } from "#/components/settings/TokenManager";
import { api } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/org-tokens")({
	component: OrgTokensPage,
});

function OrgTokensPage() {
	return (
		<TokenManager
			title={m.org_tokens_title()}
			description={m.org_tokens_desc()}
			emptyLabel={m.org_tokens_empty()}
			list={api.listOrgTokens}
			create={api.createOrgToken}
			revoke={api.revokeOrgToken}
		/>
	);
}
