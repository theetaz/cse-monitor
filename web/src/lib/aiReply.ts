import type { AIChatResponse } from "@/lib/api";
import { t } from "@/lib/i18n";

export const LLM_NOT_CONFIGURED_EN =
  "LLM not configured: no API key is set. Add a key under BYOK LLM settings (AI desk), or ask the operator to set LLM_API_KEY on the server.";

/** The "no model configured" message in the interface language. */
export function llmNotConfigured(): string {
  return t("ai.reply.notConfigured");
}

/** True when the response carries a real model reply. */
export function hasLlmReply(res: AIChatResponse): boolean {
  return res.usedLlm && res.reply.trim() !== "";
}

/**
 * Text to show for an AI chat response. Never blank: when the model was not
 * used (no key) or returned nothing, the server's reason is shown instead.
 */
export function aiReplyText(res: AIChatResponse): string {
  if (hasLlmReply(res)) return res.reply;
  return res.reason?.trim() || llmNotConfigured();
}

/** Text to show when the AI request itself failed. */
export function aiErrorText(err: unknown): string {
  const msg = err instanceof Error ? err.message : String(err);
  return t("ai.reply.failed", { msg });
}
