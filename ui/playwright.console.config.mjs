import { defineConfig } from "@playwright/test";
import { existsSync } from "node:fs";
import { resolve } from "node:path";

// UI-08 slice 1: the console's browser checks run against the REAL console (cmd/console's composition), a migrated database with the read-only console_read login and the SYNTHETIC
// identity provider, started here from the Go harness console/app/browserstack_test.go. Nothing is faked in the browser except the lost connection, which a spec cuts on purpose.
// Run after `npm run build`: the harness serves ui/dist/console.
const browser = ["/usr/bin/google-chrome", "/usr/bin/chromium"].find(existsSync);
if (!browser) throw new Error("Browser tests need pre-installed Chrome or Chromium");
const port = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const bundle = resolve("dist/console");
const bin = resolve("test-results/console-stack.test");

export default defineConfig({
  testDir: "browser-console",
  fullyParallel: false,
  workers: 1,
  timeout: 60000,
  use: { baseURL: `https://127.0.0.1:${port}`, ignoreHTTPSErrors: true, launchOptions: { executablePath: browser } },
  webServer: {
    command: `cd ../services/core && go test -c -o ${bin} ./console/app && exec ${bin} -test.run '^TestBrowserStack$' -test.timeout 120m`,
    env: { NOEMA_CONSOLE_BROWSER_STACK_BUNDLE: bundle, NOEMA_CONSOLE_BROWSER_STACK_PORT: String(port) },
    url: `https://127.0.0.1:${port}/healthz`,
    ignoreHTTPSErrors: true,
    reuseExistingServer: false,
    timeout: 240000,
    gracefulShutdown: { signal: "SIGTERM", timeout: 10000 },
  },
});
