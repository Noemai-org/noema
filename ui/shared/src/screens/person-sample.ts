import { createElement as h, type ReactNode } from "react";
import { ConfirmationPacket } from "../parts/index.js";
import type { ScreenContext } from "../registry.js";
import { stateWordsOf } from "./console-sample.js";

// A sample principal's-page screen: the confirmation packet, every word by key. The data is the contract's (a fixture here); the real pages are HO's.
export interface PacketScreenData { agentName: string; madeBy: string; approved: boolean; doing: string; recordName: string; verifiedFact: string; keyValues: { label: string; value: string }[]; undoable: boolean; answerAction: string }

export function personSample(ctx: ScreenContext): ReactNode {
  const t = (k: string) => ctx.copy.t("person", k);
  const d = ctx.data as PacketScreenData;
  return h(ConfirmationPacket, { state: ctx.state, stateWords: stateWordsOf(ctx), words: {
    heading: t("packet.heading"), agentLead: t("packet.agent"), approved: t("packet.approved"), notApproved: t("packet.not-approved"), doingLead: t("packet.doing"), recordLead: t("packet.record"),
    verifiedLead: t("packet.verified"), valuesLead: t("packet.values"), undoable: t("packet.undoable"), notUndoable: t("packet.not-undoable"), no: t("packet.no"), yes: t("packet.yes"), details: t("packet.details") },
  data: { agent: { name: d.agentName, madeBy: d.madeBy, enterpriseApproved: d.approved }, doing: d.doing, record: { name: d.recordName, verifiedFact: d.verifiedFact }, keyValues: d.keyValues, undoable: d.undoable, answerAction: d.answerAction } });
}
