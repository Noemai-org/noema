import type { StateName } from "../registry.js";
import { LinkButton, Panel } from "./Basic.js";
import { useStr } from "../copy.js";

const TONE: Record<Exclude<StateName, "normal">, "neutral" | "unknown" | "refused" | "information"> = {
  loading: "information", empty: "neutral", partly_unavailable: "unknown", stale: "unknown", denied: "refused", refused: "refused", held: "unknown", long_running: "information",
};

/** One panel for every non-normal state of a screen: what it means, and the one button that does something (E34: no dead end). */
export function StatePanel({ state, href }: { state: Exclude<StateName, "normal">; href: string }) {
  const title = useStr(`state.${state}.title`);
  const body = useStr(`state.${state}.body`);
  const action = useStr(`state.${state}.action`);
  return (
    <Panel tone={TONE[state]} label={title}>
      <h2 data-state={state}>{title}</h2>
      <p>{body}</p>
      <div className="actions"><LinkButton href={href} primary>{action}</LinkButton></div>
    </Panel>
  );
}
