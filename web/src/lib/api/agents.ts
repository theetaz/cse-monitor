import { apiFetch, apiErrorMessage } from "@/lib/session";
import { fetchJSON } from "@/lib/api";
import { loadLLMConfig, type LLMConfig } from "@/lib/llmConfig";
import type { AIFact, AISummary, ChatMessage, ChatThread } from "@/lib/api/ai";

// AI agents (roadmap 3.1, 3.2, 3.5 and C8; backend internal/api/ai_agents_handlers.go):
// the tool-calling chat streamed over Server-Sent Events, personal API tokens for MCP clients,
// morning briefs and news digests, and the AI chart read.

/** One tool the chat model called; ref (T1, T2 …) is the citation id of its result. */
export interface ToolCallRecord {
  ref: string;
  step: number;
  name: string;
  args: unknown;
  label: string;
  summary?: string;
  error?: string;
  chars: number;
  truncated?: boolean;
  durationMs: number;
}

export interface AgentChatMessage extends ChatMessage {
  toolCalls?: ToolCallRecord[] | null;
}

export interface AgentTurn {
  question: AgentChatMessage;
  answer: AgentChatMessage;
  label: string;
  reason?: string;
  unknownCitations?: string[];
  toolCalls: ToolCallRecord[];
  steps: number;
  tokensUsed: number;
  tokenBudget: number;
  stoppedBy?: string;
}

export type AgentStreamEvent =
  | { type: "start"; model?: string; usesModel: boolean }
  | { type: "step"; step: number }
  | { type: "tool_call" | "tool_result"; step: number; call: ToolCallRecord }
  | { type: "notice"; step: number; message: string }
  | { type: "done"; turn: AgentTurn }
  | { type: "error"; error: string };

export interface ScopedChatThread extends ChatThread {
  scope?: "stock" | "market";
  messages?: AgentChatMessage[];
}

export interface APIToken {
  id: number;
  name: string;
  prefix: string;
  scopes: string[];
  createdAt: string;
  lastUsedAt?: string | null;
  expiresAt?: string | null;
  revokedAt?: string | null;
}

export interface MCPInfo {
  /** Absolute endpoint as the server sees it (PUBLIC_API_URL when set). */
  endpoint: string;
  endpointPath: string;
  publicUrlSet: boolean;
  transport: string;
  protocolVersions: string[];
  server: { name: string; version: string };
  scopes: { id: string; label: string; description: string }[];
  anonymous: boolean;
  tokensEnabled: boolean;
  tools: { name: string; title: string; description: string; scope: string }[];
}

export type BriefKind = "morning" | "digest";

export interface Brief {
  id: number;
  kind: BriefKind;
  forDate: string;
  title: string;
  usedLlm: boolean;
  model?: string;
  trigger: string;
  createdAt: string;
}

export type BriefSummary = Omit<AISummary, "kind"> & { kind: string };

export interface BriefSettings {
  morningEnabled: boolean;
  morningTime: string;
  digestEnabled: boolean;
  digestTime: string;
  push: boolean;
  lastMorningDate?: string;
  lastDigestDate?: string;
  updatedAt?: string;
}

export interface BriefSchedule {
  timezone: string;
  morning: { earliest: string; latest: string };
  digest: { earliest: string; latest: string };
  tradingDaysOnly: boolean;
  usesServerModel: boolean;
  note: string;
}

export interface BriefSettingsView {
  settings: BriefSettings;
  personal: boolean;
  schedule: BriefSchedule;
  push?: { enabled: boolean; publicKey?: string; reason?: string };
}

export interface IndicatorValue {
  key: string;
  label: string;
  asOf?: string;
  values: Record<string, number>;
  note?: string;
}

export interface ChartAnalysis {
  symbol: string;
  name?: string;
  asOf?: string;
  close?: number;
  bars: number;
  provisional?: boolean;
  returnsPct: Record<string, number | null>;
  high52w?: number;
  low52w?: number;
  volumeVsAvg20?: number;
  indicators: IndicatorValue[];
  readings: { id: string; title: string; value: string; tone: string; summary: string }[];
  levels: { kind: string; price: number; low: number; high: number; touches: number; lastTouch: string; distancePct: number }[];
  events: { id: string; date: string; kind: string; title: string; source: string }[];
  source: string;
  notes?: string[];
  heuristic: string;
}

const json = (body: unknown, method = "POST"): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

/** Parses a text/event-stream body and calls onEvent for every event until the stream ends. */
async function readSSE(res: Response, onEvent: (name: string, data: string) => void, signal?: AbortSignal) {
  const reader = res.body?.getReader();
  if (!reader) throw new Error("streaming is not supported by this browser");
  const decoder = new TextDecoder();
  let buf = "";
  const flush = (block: string) => {
    let name = "message";
    const data: string[] = [];
    for (const line of block.split("\n")) {
      if (line.startsWith("event:")) name = line.slice(6).trim();
      else if (line.startsWith("data:")) data.push(line.slice(5).trimStart());
    }
    if (data.length) onEvent(name, data.join("\n"));
  };
  for (;;) {
    if (signal?.aborted) {
      await reader.cancel();
      return;
    }
    const { value, done } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true }).replace(/\r\n/g, "\n");
    let idx: number;
    while ((idx = buf.indexOf("\n\n")) >= 0) {
      flush(buf.slice(0, idx));
      buf = buf.slice(idx + 2);
    }
  }
  if (buf.trim()) flush(buf);
}

/**
 * Asks a saved thread a question with the tool-calling loop, streaming tool calls as they run.
 * Resolves with the stored turn; rejects on HTTP or stream errors.
 */
async function streamChat(
  threadId: number,
  content: string,
  llm: LLMConfig,
  onEvent: (e: AgentStreamEvent) => void,
  signal?: AbortSignal
): Promise<AgentTurn> {
  const res = await apiFetch(`/api/v1/ai/threads/${threadId}/messages/stream`, {
    ...json({ content, llm }),
    headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
    signal,
  });
  if (!res.ok) throw new Error(await apiErrorMessage(res));
  let turn: AgentTurn | null = null;
  let failure: string | null = null;
  await readSSE(
    res,
    (name, data) => {
      let v: Record<string, unknown>;
      try {
        v = JSON.parse(data) as Record<string, unknown>;
      } catch {
        return;
      }
      switch (name) {
        case "start":
          onEvent({ type: "start", model: v.model as string | undefined, usesModel: Boolean(v.usesModel) });
          break;
        case "step":
          onEvent({ type: "step", step: Number(v.step) });
          break;
        case "tool_call":
        case "tool_result":
          if (v.call) onEvent({ type: name, step: Number(v.step), call: v.call as ToolCallRecord });
          break;
        case "notice":
          onEvent({ type: "notice", step: Number(v.step), message: String(v.message ?? "") });
          break;
        case "done":
          turn = v as unknown as AgentTurn;
          onEvent({ type: "done", turn });
          break;
        case "error":
          failure = String(v.error ?? "AI request failed");
          onEvent({ type: "error", error: failure });
          break;
      }
    },
    signal
  );
  if (failure) throw new Error(failure);
  if (!turn) throw new Error("The answer stream ended early; reload the conversation to see if it was saved.");
  return turn;
}

/** Whether the browser holds its own model settings (a key, or a local endpoint such as Ollama). */
export function hasBYOK(cfg: LLMConfig = loadLLMConfig()): boolean {
  return Boolean(cfg.apiKey.trim()) || /\/\/(localhost|127\.0\.0\.1)[:/]/.test(cfg.baseUrl);
}

/**
 * The model settings to send with an AI request: the browser's own (BYOK) when set, otherwise an
 * empty config so the server's configured model (LLM_BASE_URL, LLM_API_KEY, LLM_MODEL) applies,
 * instead of the browser's default OpenAI URL without a key overriding it.
 */
export function agentLLMConfig(): LLMConfig {
  const cfg = loadLLMConfig();
  return hasBYOK(cfg) ? cfg : { baseUrl: "", model: "", apiKey: "" };
}

/** The MCP endpoint to give clients: PUBLIC_API_URL when configured, else this app's origin. */
export function mcpEndpoint(info?: MCPInfo): string {
  if (info?.publicUrlSet) return info.endpoint;
  return `${window.location.origin}${info?.endpointPath ?? "/api/v1/mcp"}`;
}

export const agentsApi = {
  streamChat,
  marketThreads: () =>
    fetchJSON<{ threads: ScopedChatThread[]; personal: boolean }>("/api/v1/ai/threads?scope=market"),
  createMarketThread: (title?: string) => fetchJSON<ScopedChatThread>("/api/v1/ai/threads", json({ scope: "market", title })),
  thread: (id: number) => fetchJSON<ScopedChatThread>(`/api/v1/ai/threads/${id}`),

  mcpInfo: () => fetchJSON<MCPInfo>("/api/v1/mcp/info"),
  tokens: () => fetchJSON<{ tokens: APIToken[]; personal: boolean; guest?: boolean }>("/api/v1/tokens"),
  createToken: (name: string, scopes: string[], expiresDays: number) =>
    fetchJSON<{ token: string; info: APIToken; note: string }>("/api/v1/tokens", json({ name, scopes, expiresDays })),
  revokeToken: async (id: number) => {
    const res = await apiFetch(`/api/v1/tokens/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(await apiErrorMessage(res));
  },

  briefs: (kind?: BriefKind) =>
    fetchJSON<{ briefs: Brief[]; personal: boolean }>(`/api/v1/ai/briefs${kind ? `?kind=${kind}` : ""}`),
  brief: (id: number) => fetchJSON<{ brief: Brief; summary: BriefSummary }>(`/api/v1/ai/briefs/${id}`),
  briefSettings: () => fetchJSON<BriefSettingsView>("/api/v1/ai/briefs/settings"),
  saveBriefSettings: (s: BriefSettings) => fetchJSON<BriefSettingsView>("/api/v1/ai/briefs/settings", json(s)),
  generateBrief: (kind: BriefKind, llm: LLMConfig, deliver = false) =>
    fetchJSON<{ brief: Brief; summary: BriefSummary }>("/api/v1/ai/briefs/generate", json({ kind, llm, deliver })),

  chartRead: (symbol: string, llm: LLMConfig, indicators?: string[]) =>
    fetchJSON<{ summary: BriefSummary; analysis: ChartAnalysis }>(
      `/api/v1/charts/${encodeURIComponent(symbol)}/ai-read`,
      json({ llm, indicators })
    ),
};

/** The facts a message cites, plus a fact per tool result so [T#] chips resolve. */
export function citableFacts(citations: AIFact[] | null | undefined, calls: ToolCallRecord[] | null | undefined): AIFact[] {
  const out = [...(citations ?? [])];
  for (const c of calls ?? []) {
    if (c.error || out.some((f) => f.id === c.ref)) continue;
    out.push({
      id: c.ref,
      subject: "tool",
      section: "Tool",
      label: c.label,
      value: c.summary || "tool result",
      source: `CSE Monitor tool ${c.name}`,
      volatile: true,
    });
  }
  return out;
}

export { hasPendingBrief, onBriefLink, takePendingBrief } from "@/lib/briefLink";
