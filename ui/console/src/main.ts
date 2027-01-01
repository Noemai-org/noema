import { createElement } from "react";
import { createRoot } from "react-dom/client";
import { Console } from "./shell.js";

const app = document.getElementById("app");
if (app) createRoot(app).render(createElement(Console));
