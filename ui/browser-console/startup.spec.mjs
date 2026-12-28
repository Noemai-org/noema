import { test, expect } from "@playwright/test";
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";

// UI-08 slice 1 (AGENT-16, A2028): the process of a REAL tenant refuses to start with a value missing or labelled SYNTHETIC. It is the real binary, run with a real environment; the refusal comes
// before any file, database or address is touched, so nothing here needs the stack.
const core = resolve("../services/core");
const run = (env) => spawnSync("go", ["run", "./cmd/console"], { cwd: core, env: { PATH: process.env.PATH, HOME: process.env.HOME, GOCACHE: process.env.GOCACHE ?? "", GOFLAGS: "-mod=mod", ...env }, encoding: "utf8", timeout: 180000 });

const complete = {
  NOEMA_CONSOLE_TENANT_ID: "ten_realx", NOEMA_CONSOLE_TENANT_CLASS: "REAL", NOEMA_CONSOLE_VALUES_ORIGIN: "ENTERPRISE", NOEMA_CONSOLE_LISTEN_ADDR: "127.0.0.1:1",
  NOEMA_CONSOLE_TLS_CERT_FILE: "/nonexistent/a", NOEMA_CONSOLE_TLS_KEY_FILE: "/nonexistent/b", NOEMA_CONSOLE_DSN_FILE: "/nonexistent/c", NOEMA_CONSOLE_BUNDLE_DIR: "/nonexistent/d",
  NOEMA_CONSOLE_OIDC_ISSUER: "https://idp.example.invalid", NOEMA_CONSOLE_OIDC_CLIENT_ID: "c", NOEMA_CONSOLE_OIDC_CLIENT_SECRET_FILE: "/nonexistent/e",
  NOEMA_CONSOLE_OIDC_REDIRECT_URI: "https://console.example.invalid/console/v1/login/callback", NOEMA_CONSOLE_OIDC_AUTHORIZE_URL: "https://idp.example.invalid/authorize",
  NOEMA_CONSOLE_OIDC_TOKEN_URL: "https://idp.example.invalid/token", NOEMA_CONSOLE_OIDC_KEYS_FILE: "/nonexistent/f", NOEMA_CONSOLE_OIDC_ALG: "ES256", NOEMA_CONSOLE_OIDC_GROUPS_CLAIM: "groups",
  NOEMA_CONSOLE_OIDC_GROUP_MAP_FILE: "/nonexistent/g", NOEMA_CONSOLE_SESSION_ABSOLUTE_SECONDS: "3600", NOEMA_CONSOLE_SESSION_IDLE_SECONDS: "600", NOEMA_CONSOLE_FRESH_LOGIN_MAX_AGE_SECONDS: "300", NOEMA_CONSOLE_FRESH_LOGIN_ALLOWED_AMR: "pwd,hwk", NOEMA_CONSOLE_FRESH_LOGIN_POSSESSION_AMR: "hwk",
  NOEMA_CONSOLE_PENDING_LOGIN_SECONDS: "120", NOEMA_CONSOLE_CREDENTIAL_MAX_LIFETIME_SECONDS: "300", NOEMA_CONSOLE_CLOCK_SKEW_SECONDS: "60", NOEMA_CONSOLE_IDP_TIMEOUT_MS: "10000",
  NOEMA_CONSOLE_DB_TIMEOUT_MS: "5000", NOEMA_CONSOLE_ACTION_SCAN_MAX: "500", NOEMA_CONSOLE_MAX_SESSIONS: "100", NOEMA_CONSOLE_MAX_SESSIONS_PER_PRINCIPAL: "3", NOEMA_CONSOLE_PAGE_SIZE: "25", NOEMA_CONSOLE_PAGE_SIZE_MAX: "50", NOEMA_CONSOLE_ANALYTICS_ROWS_MAX: "20000",
  NOEMA_CONSOLE_HEARTBEAT_SECONDS: "15", NOEMA_CONSOLE_REFRESH_SECONDS: "10", NOEMA_CONSOLE_HEADER_TIMEOUT_MS: "5000", NOEMA_CONSOLE_READ_TIMEOUT_MS: "10000",
  NOEMA_CONSOLE_WRITE_TIMEOUT_MS: "10000", NOEMA_CONSOLE_IDLE_TIMEOUT_MS: "60000", NOEMA_CONSOLE_MAX_HEADER_BYTES: "16384",
  NOEMA_CONSOLE_OIDC_ACTION_REDIRECT_URI: "https://console.example.invalid/console/v1/actions/callback", NOEMA_CONSOLE_OPS_URL: "https://ops.example.invalid:9443",
  NOEMA_CONSOLE_OPS_CA_FILE: "/nonexistent/h", NOEMA_CONSOLE_OPS_CLIENT_CERT_FILE: "/nonexistent/i", NOEMA_CONSOLE_OPS_CLIENT_KEY_FILE: "/nonexistent/j", NOEMA_CONSOLE_OPS_TIMEOUT_MS: "5000",
  NOEMA_CONSOLE_ACTION_PENDING_SECONDS: "300",
  NOEMA_CONSOLE_PACK_DIR: "/nonexistent/k", NOEMA_CONSOLE_PACK_MANIFEST: "demo/manifest.v1.json", NOEMA_CONSOLE_PACK_MAX_BYTES: "1048576",
};

test("a real tenant with the idle length missing does not start, and the message names the setting and no value", () => {
  const { NOEMA_CONSOLE_SESSION_IDLE_SECONDS: _omitted, ...env } = complete;
  const r = run(env);
  expect(r.status).toBe(1);
  expect(r.stderr).toContain("NOEMA_CONSOLE_SESSION_IDLE_SECONDS");
  expect(r.stderr).not.toContain("ten_realx");
  expect(r.stdout).toBe("");
});

test("a real tenant with the address of the ops process missing does not start: the console has no other way to write", () => {
  const { NOEMA_CONSOLE_OPS_URL: _omitted, ...env } = complete;
  const r = run(env);
  expect(r.status).toBe(1);
  expect(r.stderr).toContain("NOEMA_CONSOLE_OPS_URL");
  expect(r.stdout).toBe("");
});

test("a real tenant on values labelled SYNTHETIC does not start", () => {
  const r = run({ ...complete, NOEMA_CONSOLE_VALUES_ORIGIN: "SYNTHETIC" });
  expect(r.status).toBe(1);
  expect(r.stderr).toContain("NOEMA_CONSOLE_VALUES_ORIGIN");
});

test("with every value present the next refusal is the first file it cannot read, not a setting", () => {
  const r = run(complete);
  expect(r.status).toBe(1);
  expect(r.stderr).not.toContain("required settings are missing");
  expect(r.stderr).toContain("NOEMA_CONSOLE_DSN_FILE");
});
