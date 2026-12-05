import { useCallback, useEffect, useRef } from "react";

export type LinkGroup = "A" | "B" | "OFF";

export type TerminalSyncMessage =
  | { type: "SELECT_SYMBOL"; group: LinkGroup; symbol: string; senderId: string }
  | { type: "SELECT_INVESTOR"; group: LinkGroup; investor: string; senderId: string };

const CHANNEL_NAME = "cse-monitor-terminal-sync-v1";

/**
 * Real-time cross-window / multi-monitor synchronization over BroadcastChannel.
 * Any pop-out window or split pane in the same Link Group (A or B) updates instantaneously
 * when a ticker or investor is selected in another monitor window.
 */
export function useTerminalSync(
  group: LinkGroup,
  handlers: {
    onSymbol?: (symbol: string) => void;
    onInvestor?: (investor: string) => void;
  }
) {
  const senderIdRef = useRef(`win_${Math.random().toString(36).slice(2, 10)}`);
  const handlersRef = useRef(handlers);
  handlersRef.current = handlers;

  useEffect(() => {
    if (typeof window === "undefined" || typeof BroadcastChannel === "undefined" || group === "OFF") {
      return;
    }
    const ch = new BroadcastChannel(CHANNEL_NAME);
    ch.onmessage = (ev: MessageEvent<TerminalSyncMessage>) => {
      const msg = ev.data;
      if (!msg || msg.senderId === senderIdRef.current || msg.group !== group) return;
      if (msg.type === "SELECT_SYMBOL" && msg.symbol) {
        handlersRef.current.onSymbol?.(msg.symbol);
      } else if (msg.type === "SELECT_INVESTOR" && msg.investor) {
        handlersRef.current.onInvestor?.(msg.investor);
      }
    };
    return () => ch.close();
  }, [group]);

  const broadcastSymbol = useCallback(
    (symbol: string, overrideGroup?: LinkGroup) => {
      const targetGroup = overrideGroup ?? group;
      if (
        typeof window === "undefined" ||
        typeof BroadcastChannel === "undefined" ||
        targetGroup === "OFF"
      ) {
        return;
      }
      const ch = new BroadcastChannel(CHANNEL_NAME);
      ch.postMessage({
        type: "SELECT_SYMBOL",
        group: targetGroup,
        symbol,
        senderId: senderIdRef.current,
      } satisfies TerminalSyncMessage);
      ch.close();
    },
    [group]
  );

  const broadcastInvestor = useCallback(
    (investor: string, overrideGroup?: LinkGroup) => {
      const targetGroup = overrideGroup ?? group;
      if (
        typeof window === "undefined" ||
        typeof BroadcastChannel === "undefined" ||
        targetGroup === "OFF"
      ) {
        return;
      }
      const ch = new BroadcastChannel(CHANNEL_NAME);
      ch.postMessage({
        type: "SELECT_INVESTOR",
        group: targetGroup,
        investor,
        senderId: senderIdRef.current,
      } satisfies TerminalSyncMessage);
      ch.close();
    },
    [group]
  );

  return { broadcastSymbol, broadcastInvestor };
}

export function openPopoutWindow(opts: {
  module: string;
  symbol?: string;
  investor?: string;
  group?: LinkGroup;
}): Window | null {
  const params = new URLSearchParams();
  params.set("popout", opts.module);
  if (opts.symbol) params.set("symbol", opts.symbol);
  if (opts.investor) params.set("investor", opts.investor);
  params.set("group", opts.group || "A");
  const url = `${window.location.origin}/?${params.toString()}`;
  return window.open(
    url,
    `cse_monitor_${opts.module}_${Date.now()}`,
    "popup=yes,width=1280,height=840,resizable=yes,scrollbars=yes"
  );
}
