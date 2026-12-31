import { renderToStaticMarkup } from "react-dom/server";
import { StaticRouter } from "react-router";
import { App } from "./App";
import "./styles/base.css";

/** Turns one address into HTML with no browser. tools/words.mjs uses it to read every word on a screen. */
export function render(address: string): string {
  return renderToStaticMarkup(<StaticRouter location={address}><App /></StaticRouter>);
}
