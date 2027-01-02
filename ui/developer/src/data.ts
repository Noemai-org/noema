import { createContext, useContext } from "react";

// Layer 1 data the portal draws from. The build and the tests load it from files (contracts digest, scenarios, faults, examples); no screen types any of it.
export interface Field { name: string; type: string; required: boolean; enum?: string[]; minLength?: number; maxLength?: number; minimum?: number; maximum?: number; minItems?: number; maxItems?: number }
export interface Digest { name: string; required: string[]; properties: Field[]; defs: Record<string, { enum?: string[]; properties?: Field[] }> }
export interface Scenario { id: string; profile: "workforce" | "personal" | "shared"; allowed_outcomes: string[]; family: string; faults: string[] }
export interface Fault { id: string; kind: string; producer: string; ref: string | null; available: boolean }
export interface Example { id: string; language: string; code: string }
export interface PortalData {
  apiVersion: string;
  contracts: Record<string, Digest>;
  scenarios: Scenario[];
  faults: Fault[];
  examples: Record<string, Example>;
}
export const DataContext = createContext<PortalData | null>(null);
export function useData(): PortalData {
  const d = useContext(DataContext);
  if (!d) throw new Error("no portal data provided");
  return d;
}
export const NINE_STAGES_CONTRACT = "console-action-detail.v1";
export const ERRORS_CONTRACT = "errors.v5";
