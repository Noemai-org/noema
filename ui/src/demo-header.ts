import { createElement as h } from "react";

// The demo indicator is static, not a claim that any particular backend data
// is synthetic. A backend label is still required before showing Vellum data.
export function DemoHeader() {
  return h("header", { className: "demo-header" },
    h("h1", null, "Noema"),
    h("span", { className: "synthetic-badge" }, "SYNTHETIC"));
}
