import { ContractError, parseApprovalPacketV1, parseApprovalPacketViewV1, type ApprovalPacketV1, type ApprovalPacketViewV1 } from "./contract_types/operator.js";

// A reviver visits only the last duplicate member. Scan JSON string tokens as
// well, so an earlier shadowed amount_minor cannot hide a decimal token.
function rejectShadowedMoneyTokens(raw: string): void {
  for (let i = 0; i < raw.length; i++) {
    if (raw[i] !== '"') continue;
    const start = i++;
    while (i < raw.length && raw[i] !== '"') {
      if (raw[i] === "\\") i++;
      i++;
    }
    const key = JSON.parse(raw.slice(start, i + 1)) as unknown;
    if (key !== "amount_minor") continue;
    let j = i + 1;
    while (/\s/u.test(raw[j] ?? "") && j < raw.length) j++;
    if (raw[j] !== ":") continue;
    j++;
    while (/\s/u.test(raw[j] ?? "") && j < raw.length) j++;
    if (!/[0-9-]/u.test(raw[j] ?? "")) continue;
    const startNumber = j;
    while (j < raw.length && !/[\s,}\]]/u.test(raw[j] ?? "")) j++;
    if (/[.eE]/u.test(raw.slice(startNumber, j))) throw new ContractError("$", "money requires an integer token");
  }
}

// JSON.parse normally erases whether a number was written as 20, 20.0 or 2e1.
// Money v1 accepts integer tokens only. Refuse the packet if the engine cannot
// supply the original token; the caller must bound bytes before buffering.
function parseMoneySafe(raw: string): unknown {
  try {
    const parse = JSON.parse as unknown as (text: string, reviver: (this: unknown, key: string, value: unknown, context?: { source?: string }) => unknown) => unknown;
    const decoded = parse(raw, function (key, value, context) {
      if (key === "amount_minor" && typeof value === "number") {
        if (typeof context?.source !== "string" || /[.eE]/u.test(context.source)) throw new ContractError("$", "money requires an integer token");
      }
      return value;
    });
    rejectShadowedMoneyTokens(raw);
    return decoded;
  } catch (error) {
    if (error instanceof ContractError) throw error;
    if (error instanceof SyntaxError || error instanceof TypeError) throw new ContractError("$", "invalid approval packet");
    throw error;
  }
}

export function parseApprovalPacketText(raw: string): ApprovalPacketV1 {
  return parseApprovalPacketV1(parseMoneySafe(raw));
}

export function parseApprovalPacketViewText(raw: string): ApprovalPacketViewV1 {
  return parseApprovalPacketViewV1(parseMoneySafe(raw));
}
