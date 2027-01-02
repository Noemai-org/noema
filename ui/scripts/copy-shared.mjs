import { cpSync, rmSync } from "node:fs";

// UI-05 (A2402 ruling of 1 Jan 2027): the shared parts (ui/shared/src) are copied into src/shared before the build, so the benchmark pages draw the one Brand part and the tsconfig and the build/js paths stay as they are.
// src/shared is a build product and is ignored by git; edit ui/shared/src, never the copy.
rmSync("src/shared", { recursive: true, force: true });
cpSync("shared/src", "src/shared", { recursive: true });
