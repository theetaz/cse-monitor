import { apiFetch, apiErrorMessage } from "@/lib/session";
import { fetchJSON } from "@/lib/api";
import type { LLMConfig } from "@/lib/llmConfig";

// Grounded AI summaries and saved stock chats (backend: internal/llm, internal/store/ai_facts.go).
// Every answer cites numbered facts from stored data; without an LLM key the server returns a
// labelled structured summary or fact lookup instead.

export interface AIFact {
  id: string;
  subject: string;
  section: string;
  label: string;
  value: string;
  source: string;
  asOf?: string;
  page?: number;
  volatile?: boolean;
}

export interface AISummary {
  kind: "stock" | "filing" | "compare";
  subject: string;
  title: string;
  label: string;
  text: string;
  usedLlm: boolean;
  model?: string;
  reason?: string;
  citations: AIFact[];
  unknownCitations?: string[];
  facts: AIFact[];
  gaps?: string[];
  pagesRead?: number[];
  pages?: number;
  factsHash: string;
  generatedAt: string;
  cached: boolean;
  disclaimer: string;
}

export interface ChatMessage {
  id: number;
  role: "user" | "assistant";
  content: string;
  citations: AIFact[] | null;
  usedLlm: boolean;
  model?: string;
  createdAt: string;
}

export interface ChatThread {
  id: number;
  title: string;
  symbols: string[];
  createdAt: string;
  updatedAt: string;
  messages?: ChatMessage[];
  messageCount: number;
}

export interface ChatTurn {
  question: ChatMessage;
  answer: ChatMessage;
  label: string;
  reason?: string;
  unknownCitations?: string[];
}

const json = (body: unknown): RequestInit => ({
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

export const aiApi = {
  /** Cached AI summary when the data is unchanged, else the structured summary. Never calls the model. */
  stockSummary: (symbol: string) =>
    fetchJSON<AISummary>(`/api/v1/stocks/${encodeURIComponent(symbol)}/ai/summary`),
  generateStockSummary: (symbol: string, llm: LLMConfig, refresh: boolean) =>
    fetchJSON<AISummary>(`/api/v1/stocks/${encodeURIComponent(symbol)}/ai/summary`, json({ llm, refresh })),
  filingSummary: (symbol: string, pdfUrl: string, llm: LLMConfig, refresh = false) =>
    fetchJSON<AISummary>(`/api/v1/stocks/${encodeURIComponent(symbol)}/filings/summary`, json({ pdfUrl, llm, refresh })),
  compareSummary: (symbols: [string, string], llm: LLMConfig, refresh = false) =>
    fetchJSON<AISummary>("/api/v1/ai/compare/summary", json({ symbols, llm, refresh })),
  threads: (symbol?: string) =>
    fetchJSON<{ threads: ChatThread[]; personal: boolean }>(
      `/api/v1/ai/threads${symbol ? `?symbol=${encodeURIComponent(symbol)}` : ""}`
    ),
  thread: (id: number) => fetchJSON<ChatThread>(`/api/v1/ai/threads/${id}`),
  createThread: (symbols: string[], title?: string) =>
    fetchJSON<ChatThread>("/api/v1/ai/threads", json({ symbols, title })),
  renameThread: (id: number, title: string) =>
    fetchJSON<{ id: number; title: string }>(`/api/v1/ai/threads/${id}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title }),
    }),
  deleteThread: async (id: number) => {
    const res = await apiFetch(`/api/v1/ai/threads/${id}`, { method: "DELETE" });
    if (!res.ok) throw new Error(await apiErrorMessage(res));
  },
  ask: (id: number, content: string, llm: LLMConfig) =>
    fetchJSON<ChatTurn>(`/api/v1/ai/threads/${id}/messages`, json({ content, llm })),
  /** Downloads the conversation as Markdown (the browser keeps the session cookie). */
  exportURL: (id: number) => `/api/v1/ai/threads/${id}/export.md`,
};
