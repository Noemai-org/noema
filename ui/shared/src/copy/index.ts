import type { CopyBundle } from "../copy.js";
import { console_ } from "./console.js";
import { person_ } from "./person.js";
import { developer_ } from "./developer.js";
import { sandbox_ } from "./sandbox.js";
import { signin_ } from "./signin.js";

/** The copy of the product: one file for each surface. Replacing any one of them replaces every word of that surface. */
export const COPY: CopyBundle = { console: console_, person: person_, developer: developer_, sandbox: sandbox_, signin: signin_ };
