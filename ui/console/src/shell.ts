// UI-08 slice 1 (REQ-UI-003; design note 10 and 18): the console's shell. Every screen has the tenant's name, the SYNTHETIC badge, the kill switch's state, the time the backend read it and a clear
// notice when live updates are lost. The page shows what the backend sent and nothing else; a screen that is not built says so and shows no figure. The writes of this release (slice 2) are the
// emergency stop and its release, offered only to a person whose session lists them, and the capabilities screen's mode change; each is made by the backend with the person's own sign-in.
import { createElement as h, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { endSession, loadSession } from "./client.js";
import { OutcomeNote, StopControl, useReturn } from "./actions.js";
import { CapabilitiesScreen, NO_SOURCE } from "./capabilities-view.js";
import { Approvals } from "./approvals-view.js";
import { ActionItems } from "./action-items-view.js";
import { AnalyticsScreen } from "./analytics-view.js";
import { DashboardScreen } from "./dashboard-view.js";
import { DefinitionsScreen } from "./definitions-view.js";
import { Handoffs } from "./handoffs-view.js";
import { HealthScreen } from "./health-view.js";
import { waitingText } from "./handoffs.js";
import { clockTime, emptyState, roleLabel, screenLabel, SCREEN_ORDER, type Screen, type Session } from "./session.js";

type View =
  | { kind: "loading" }
  | { kind: "signedOut" }
  | { kind: "ended" }
  | { kind: "unavailable" }
  | { kind: "ready"; session: Session; csrf: string; lost: boolean };

const SIGN_IN = "/console/v1/login";

function SignInLink() {
  return h("a", { className: "console-button", href: SIGN_IN }, "Sign in");
}

function Plain({ title, children }: { title: string; children?: ReactNode }) {
  return h("main", { id: "main", className: "console-plain" }, h("h1", null, title), children);
}

export function Switch({ s, f, csrf }: { s: Session; f: typeof fetch; csrf: string }) {
  const on = s.killSwitch.on;
  return h("div", { className: on ? "console-switch console-switch-on" : "console-switch" },
    h("p", null, on ? "Emergency stop: ON. Nothing new is sent." : "Emergency stop: off"),
    on ? h("p", null, s.killSwitch.since ? `Turned on at ${clockTime(s.killSwitch.since)}` : `Turned on at: ${NO_SOURCE}`) : null,
    h("p", null, s.killSwitch.scopedBrakes > 0 ? `Scoped brakes engaged: ${s.killSwitch.scopedBrakes}` : "No scoped brakes engaged"),
    h(StopControl, { f, csrf, on, actions: s.actions }));
}

function Chrome({ s, lost, signOut, failed, f, csrf }: { s: Session; lost: boolean; signOut: () => void; failed: boolean; f: typeof fetch; csrf: string }) {
  return h("header", { className: "console-header" },
    h("div", { className: "console-brand" },
      h("p", { className: "console-product" }, "Decurrent console"),
      h("p", { className: "console-tenant" }, s.tenant.name),
      s.tenant.synthetic ? h("span", { className: "synthetic-badge" }, "SYNTHETIC") : null),
    h(Switch, { s, f, csrf }),
    h("div", { className: "console-meta" },
      s.screens.includes("handoffs") ? h("p", { className: "console-waiting" }, h("a", { href: "/handoffs" }, waitingText(s.handoffsWaiting))) : null, // the number waiting is on every page of a role that has the screen (A2050)
      h("p", null, `As of ${clockTime(s.asOf)}`),
      h("p", null, `Role: ${roleLabel(s.role)}`),
      h("button", { type: "button", onClick: signOut }, "Sign out"),
      failed ? h("p", { role: "alert" }, "Sign-out did not complete. Try again.") : null),
    h("p", { role: "status", className: "console-live" }, lost ? `Live updates are lost. This page is as of ${clockTime(s.asOf)}.` : ""));
}

function Nav({ screens, current }: { screens: Screen[]; current: string }) {
  return h("nav", { "aria-label": "Screens", className: "console-nav" },
    h("ul", null, SCREEN_ORDER.filter((x) => screens.includes(x)).map((x) =>
      h("li", { key: x }, h("a", { href: `/${x}`, "aria-current": current === `/${x}` ? "page" : undefined }, screenLabel(x))))));
}

function Body({ s, path, f, csrf, refreshKey }: { s: Session; path: string; f: typeof fetch; csrf: string; refreshKey: number }) {
  const screen = SCREEN_ORDER.find((x) => path === `/${x}`);
  if (path === "/" || path === "/index.html") {
    return h("main", { id: "main" }, h("h1", null, "Welcome"), h("p", null, "Choose a screen from the list."));
  }
  if (path === "/definitions") {
    return s.screens.includes("dashboard") || s.screens.includes("analytics") ? h(DefinitionsScreen, { f }) : h("main", { id: "main" }, h("h1", null, "This is unavailable"), h("p", null, "This screen is not available to you."));
  }
  if (!screen || !s.screens.includes(screen)) {
    return h("main", { id: "main" }, h("h1", null, "This is unavailable"), h("p", null, "This screen is not available to you."));
  }
  if (screen === "capabilities") return h(CapabilitiesScreen, { f, csrf, canChange: s.actions.includes("mode.change"), refreshKey });
  if (screen === "dashboard") return h(DashboardScreen, { f, refreshSeconds: s.refreshSeconds, refreshKey });
  if (screen === "analytics") return h(AnalyticsScreen, { f, refreshSeconds: s.refreshSeconds, refreshKey });
  if (screen === "handoffs") return h(Handoffs, { f, csrf, refreshSeconds: s.refreshSeconds, canOpenAny: s.actions.includes("handoff.open"), refreshKey });
  if (screen === "health") return h(HealthScreen, { f, refreshSeconds: s.refreshSeconds, refreshKey });
  if (screen === "approvals") return h(Approvals, { f, csrf, refreshSeconds: s.refreshSeconds, canAnswer: s.actions.includes("approval.answer"), refreshKey });
  if (screen === "actions") return h(ActionItems, { f, refreshSeconds: s.refreshSeconds, refreshKey });
  const e = emptyState(screen);
  return h("main", { id: "main" }, h("h1", null, screenLabel(screen)), h("section", { className: "console-empty" }, h("h2", null, e.title), h("p", null, e.body)));
}

export function Console({ f = fetch, path = window.location.pathname }: { f?: typeof fetch; path?: string }) {
  const [view, setView] = useState<View>({ kind: "loading" });
  const [signOutFailed, setSignOutFailed] = useState(false);
  const csrf = useRef("");
  const [refreshKey, setRefreshKey] = useState(0);
  const [dismissed, setDismissed] = useState(false);
  const first = useCallback(async () => {
    setView({ kind: "loading" });
    const r = await loadSession(f, false);
    if (r.status === "ok") {
      csrf.current = r.csrf;
      setView({ kind: "ready", session: r.session, csrf: r.csrf, lost: false });
    } else setView(r.status === "signedOut" ? { kind: "signedOut" } : { kind: "unavailable" });
  }, [f]);
  useEffect(() => { void first(); }, [first]);

  const refresh = view.kind === "ready" ? view.session.refreshSeconds : 0;
  useEffect(() => {
    if (!refresh) return undefined;
    const timer = setInterval(() => {
      void loadSession(f, true).then((r) => {
        if (r.status === "ok") { csrf.current = r.csrf; setView({ kind: "ready", session: r.session, csrf: r.csrf, lost: false }); }
        else if (r.status === "signedOut") setView({ kind: "ended" });
        else setView((v) => (v.kind === "ready" ? { ...v, lost: true } : v)); // keep the last verified state and say so
      });
    }, refresh * 1000);
    return () => clearInterval(timer);
  }, [refresh, f]);

  // the return from the identity provider: confirm the action once, then read the shell and the screen again, so what the page shows is what the backend now holds
  const reload = useCallback(() => {
    void loadSession(f, false).then((r) => { if (r.status === "ok") { csrf.current = r.csrf; setView({ kind: "ready", session: r.session, csrf: r.csrf, lost: false }); } });
    setRefreshKey((k) => k + 1);
  }, [f]);
  const outcome = useReturn(f, csrf.current, view.kind === "ready", reload);

  const signOut = useCallback(() => {
    void endSession(f, csrf.current).then((ok) => { if (ok) { setSignOutFailed(false); setView({ kind: "signedOut" }); } else setSignOutFailed(true); });
  }, [f]);

  switch (view.kind) {
    case "loading": return h("main", { id: "main", className: "console-plain" }, h("p", null, "Loading the console"));
    case "unavailable": return h(Plain, { title: "This is unavailable right now" }, h("p", null, "Try again in a moment."), h("button", { type: "button", onClick: () => void first() }, "Try again"));
    case "ended": return h("div", { role: "alert" }, h(Plain, { title: "Your session has ended" }, h("p", null, "Sign in again to continue."), h(SignInLink, null)));
    case "signedOut":
      if (path === "/refused") {
        return h(Plain, { title: "This is unavailable" }, h("p", null, "This account cannot use the console. If you think this is wrong, ask your administrator."), h(SignInLink, null));
      }
      return h(Plain, { title: "Decurrent console" }, h("p", null, "Sign in with your company account to use the console."), h(SignInLink, null));
    case "ready":
      return h("div", { className: "console-shell" },
        h(Chrome, { s: view.session, lost: view.lost, signOut, failed: signOutFailed, f, csrf: view.csrf }),
        h(Nav, { screens: view.session.screens, current: path }),
        dismissed ? null : h(OutcomeNote, { outcome, dismiss: () => setDismissed(true) }),
        h(Body, { s: view.session, path, f, csrf: view.csrf, refreshKey }));
  }
}
