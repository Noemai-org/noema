import type { CSSProperties, ElementType, ReactNode } from "react";
import { color, type Color, type Look } from "../styles/tokens";

type Props = {
  children: ReactNode;
  look?: Look;
  tone?: Color;
  /** The HTML element. Pick it for meaning (h1, h2, p, span), never for size. */
  as?: ElementType;
  /** The `w=` in a layout file: the width the words wrap at. */
  width?: number;
  align?: "left" | "right" | "center";
  className?: string;
};

/** All words on a screen go through this, or through a part that uses it. */
export function Text({ children, look = "ui", tone = "ink", as: Tag = "p", width, align, className }: Props) {
  const style: CSSProperties = { color: color(tone), maxWidth: width, textAlign: align };
  return <Tag className={className ? `${look} ${className}` : look} style={style}>{children}</Tag>;
}
