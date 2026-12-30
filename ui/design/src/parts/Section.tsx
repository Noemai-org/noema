import type { ReactNode } from "react";
import { Text } from "./Text";

type Props = { title: string; text?: string; right?: ReactNode; width?: number; gap?: number; children: ReactNode };

/** A titled part of a page: `<Section>` in a layout file. */
export function Section({ title, text, right, width, gap = 14, children }: Props) {
  return (
    <section style={{ display: "grid", gap, width, alignContent: "start" }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: text ? "flex-end" : "center" }}>
        <div style={{ display: "grid", gap: 2 }}>
          <Text as="h2" look="title">{title}</Text>
          {text ? <Text tone="faded" width={width ? width - 220 : 924}>{text}</Text> : null}
        </div>
        {right}
      </div>
      {children}
    </section>
  );
}
