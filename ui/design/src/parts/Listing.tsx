import type { ReactNode } from "react";

/** A request or a reply, exactly as the contract has it. `right` says the method or the status. */
export function Listing({ title, right, children }: { title: string; right?: string; children: ReactNode }) {
  return <div className="code"><p className="lab"><span>{title}</span><span>{right}</span></p><pre className="json"><code className="v">{children}</code></pre></div>;
}
