import { createElement as h } from "react";

// A861: the demo indicator is unconditional; it is not a claim about production data.
export function DemoHeader() {
  return h("header", { className: "demo-header" },
    h("h1", null, "Decurrent"),
    h("span", { className: "synthetic-badge" }, "SYNTHETIC"));
}
