import { m } from "#/translate/messages.js";

export interface SdkSample {
	key: string;
	label: string;
	code: string;
}

type Family = "nextjs" | "node" | "browser" | "generic";

function family(platform: string): Family {
	const p = (platform || "").toLowerCase();
	if (p.includes("nextjs")) return "nextjs";
	if (p.startsWith("node")) return "node";
	if (
		p === "javascript" ||
		p.startsWith("javascript") ||
		p.startsWith("react") ||
		p.startsWith("vue") ||
		p.startsWith("angular") ||
		p.startsWith("svelte")
	)
		return "browser";
	return "generic";
}

/** sdkSamples returns the platform-appropriate SDK snippets for a project DSN. */
export function sdkSamples(platform: string, dsn: string): SdkSample[] {
	const d = dsn || "https://<key>@your-host/<project>";
	switch (family(platform)) {
		case "nextjs":
			return nextjsSamples(d);
		case "node":
			return nodeSamples(d);
		case "browser":
			return browserSamples(d);
		default:
			return genericSamples(d);
	}
}

function nextjsSamples(dsn: string): SdkSample[] {
	return [
		{
			key: "install",
			label: m.sdk_tab_install(),
			code: `# npm
npm install @sentry/nextjs @sentry/profiling-node

# or bun
bun add @sentry/nextjs @sentry/profiling-node`,
		},
		{
			key: "init",
			label: m.sdk_tab_init(),
			code: `// instrumentation-client.ts  (browser SDK init)
import * as Sentry from "@sentry/nextjs";

Sentry.init({
  dsn: "${dsn}",
  environment: process.env.NODE_ENV,
  release: process.env.NEXT_PUBLIC_RELEASE,
  // Sample fewer transactions in production to control volume:
  tracesSampleRate: process.env.NODE_ENV === "production" ? 0.1 : 1.0,
  sendDefaultPii: false,
  integrations: [Sentry.browserTracingIntegration()],
  beforeSend(event) {
    // Drop noisy local errors before they leave the browser:
    if (event.environment === "development") return null;
    return event;
  },
});`,
		},
		{
			key: "perf",
			label: m.sdk_tab_perf(),
			code: `// sentry.server.config.ts  (server tracing + profiling)
import * as Sentry from "@sentry/nextjs";
import { nodeProfilingIntegration } from "@sentry/profiling-node";

Sentry.init({
  dsn: "${dsn}",
  tracesSampleRate: 1.0,    // capture 100% of transactions
  profilesSampleRate: 1.0,  // profile 100% of sampled transactions
  integrations: [nodeProfilingIntegration()],
  tracePropagationTargets: [/^\\//, /^https:\\/\\/api\\.example\\.com/],
});

// Wrap a slow operation in its own span:
await Sentry.startSpan({ name: "checkout", op: "task" }, async () => {
  await processOrder(cart);
});`,
		},
		{
			key: "capture",
			label: m.sdk_tab_capture(),
			code: `import * as Sentry from "@sentry/nextjs";

// Identify the user so issues show "users affected":
Sentry.setUser({ id: user.id, email: user.email });

try {
  await placeOrder(cart);
} catch (err) {
  Sentry.captureException(err, {
    level: "error",
    tags: { feature: "checkout" },
    extra: { cartId: cart.id, items: cart.items.length },
  });
  throw err;
}`,
		},
		{
			key: "config",
			label: m.sdk_tab_config(),
			code: `// next.config.ts
import { withSentryConfig } from "@sentry/nextjs";

const nextConfig = { /* your Next.js config */ };

export default withSentryConfig(nextConfig, {
  org: "my-org",
  project: "my-nextjs-project",
  silent: !process.env.CI,
  widenClientFileUpload: true, // upload source maps → readable stack traces
  disableLogger: true,
});

// instrumentation.ts — load the right config per runtime
export async function register() {
  if (process.env.NEXT_RUNTIME === "nodejs") await import("./sentry.server.config");
  if (process.env.NEXT_RUNTIME === "edge") await import("./sentry.edge.config");
}`,
		},
	];
}

function nodeSamples(dsn: string): SdkSample[] {
	return [
		{
			key: "install",
			label: m.sdk_tab_install(),
			code: `npm install @sentry/node @sentry/profiling-node`,
		},
		{
			key: "init",
			label: m.sdk_tab_init(),
			code: `// instrument.ts — import this file FIRST, before any other module
import * as Sentry from "@sentry/node";
import { nodeProfilingIntegration } from "@sentry/profiling-node";

Sentry.init({
  dsn: "${dsn}",
  environment: process.env.NODE_ENV ?? "production",
  release: process.env.RELEASE,
  tracesSampleRate: 1.0,
  profilesSampleRate: 1.0,
  integrations: [nodeProfilingIntegration()],
});

// app.ts (entrypoint)
import "./instrument"; // must be the very first import
import express from "express";`,
		},
		{
			key: "perf",
			label: m.sdk_tab_perf(),
			code: `// Tracing + profiling are enabled in instrument.ts above.
// Create a custom span around a hot path:
const span = Sentry.startInactiveSpan({ name: "db.query", op: "db" });
try {
  await db.query(sql);
} finally {
  span.end();
}

// Or wrap a block and auto-finish the span:
await Sentry.startSpan({ name: "GET /api/users", op: "http.server" }, async () => {
  return loadUsers();
});`,
		},
		{
			key: "capture",
			label: m.sdk_tab_capture(),
			code: `import express from "express";
import * as Sentry from "@sentry/node";

const app = express();

app.get("/api/users/:id", async (req, res) => {
  const user = await getUser(req.params.id);
  res.json(user);
});

// Register the error handler AFTER all controllers:
Sentry.setupExpressErrorHandler(app);

// Manual capture anywhere:
Sentry.captureException(new Error("payment failed"), {
  tags: { module: "billing" },
});`,
		},
	];
}

function browserSamples(dsn: string): SdkSample[] {
	return [
		{
			key: "install",
			label: m.sdk_tab_install(),
			code: `npm install @sentry/browser`,
		},
		{
			key: "init",
			label: m.sdk_tab_init(),
			code: `import * as Sentry from "@sentry/browser";

Sentry.init({
  dsn: "${dsn}",
  environment: import.meta.env.MODE,
  release: import.meta.env.VITE_RELEASE,
  tracesSampleRate: 1.0,
  integrations: [Sentry.browserTracingIntegration()],
  replaysOnErrorSampleRate: 0,
});`,
		},
		{
			key: "capture",
			label: m.sdk_tab_capture(),
			code: `import * as Sentry from "@sentry/browser";

Sentry.setUser({ id: user.id, email: user.email });

try {
  doRiskyThing();
} catch (err) {
  Sentry.captureException(err, { tags: { area: "ui" } });
}`,
		},
	];
}

function genericSamples(dsn: string): SdkSample[] {
	return [
		{
			key: "init",
			label: m.sdk_tab_init(),
			code: `// Initialize the Sentry SDK for your platform with this DSN.
Sentry.init({
  dsn: "${dsn}",
  tracesSampleRate: 1.0,
});`,
		},
	];
}
