import { createFileRoute } from "@tanstack/react-router";
import { TokenManager } from "#/components/settings/TokenManager";
import { api } from "#/lib/api";
import { m } from "#/translate/messages.js";

export const Route = createFileRoute("/_app/settings/tokens")({
	component: PersonalTokensPage,
});

function PersonalTokensPage() {
	return (
		<TokenManager
			title={m.tokens_personal_title()}
			description={m.tokens_personal_desc()}
			emptyLabel={m.security_tokens_empty()}
			list={api.listTokens}
			create={api.createToken}
			revoke={api.revokeToken}
		/>
	);
}
