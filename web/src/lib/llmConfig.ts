export interface LLMConfig {
  baseUrl: string;
  model: string;
  apiKey: string;
}

const STORAGE_KEY = "cse-byok-llm";

export const LLM_PRESETS: Record<string, { label: string; baseUrl: string; model: string }> = {
  openai: { label: "OpenAI", baseUrl: "https://api.openai.com/v1", model: "gpt-4o-mini" },
  gemini: {
    label: "Google Gemini",
    baseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
    model: "gemini-2.5-flash",
  },
  openrouter: {
    label: "OpenRouter",
    baseUrl: "https://openrouter.ai/api/v1",
    model: "anthropic/claude-3.5-sonnet",
  },
  ollama: {
    label: "Ollama (Local)",
    baseUrl: "http://localhost:11434/v1",
    model: "llama3.1",
  },
};

export function loadLLMConfig(): LLMConfig {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (raw) return JSON.parse(raw) as LLMConfig;
  } catch {
    // ignore storage errors
  }
  return { baseUrl: "https://api.openai.com/v1", model: "gpt-4o-mini", apiKey: "" };
}

export function saveLLMConfig(cfg: LLMConfig) {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(cfg));
  } catch {
    // ignore storage errors
  }
}

/** Whether the browser holds its own model settings (a key, or a local endpoint such as Ollama). */
export function hasBYOK(cfg: LLMConfig = loadLLMConfig()): boolean {
  return Boolean(cfg.apiKey.trim()) || /\/\/(localhost|127\.0\.0\.1)[:/]/.test(cfg.baseUrl);
}

/**
 * The model settings to send with any AI request: the browser's own (BYOK) when set, otherwise an
 * empty config so the server's configured model (LLM_BASE_URL, LLM_API_KEY, LLM_MODEL) applies,
 * instead of the browser's default OpenAI URL and model without a key overriding it. The server
 * applies the same rule (llm.ResolveConfig), so older clients are safe too.
 */
export function requestLLMConfig(): LLMConfig {
  const cfg = loadLLMConfig();
  return hasBYOK(cfg) ? cfg : { baseUrl: "", model: "", apiKey: "" };
}
