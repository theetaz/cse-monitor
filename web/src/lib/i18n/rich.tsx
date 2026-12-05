import { Fragment, type ReactNode } from "react";
import { t, type MessageVars, type TKey } from "./index";

const MARK = "\u0001";

/**
 * Translates a message whose arguments include React nodes, e.g.
 * richT("shell.auth.oauthHint", { env: <code>.env</code> }). String and
 * number arguments are formatted as usual.
 */
export function richT(key: TKey, vars: Record<string, ReactNode>): ReactNode {
  const plain: MessageVars = {};
  const nodes: ReactNode[] = [];
  for (const [k, v] of Object.entries(vars)) {
    if (typeof v === "string" || typeof v === "number") plain[k] = v;
    else {
      plain[k] = `${MARK}${nodes.length}${MARK}`;
      nodes.push(v);
    }
  }
  const parts = t(key, plain).split(MARK);
  return parts.map((part, i) => <Fragment key={i}>{i % 2 === 1 ? nodes[Number(part)] : part}</Fragment>);
}
