import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { syncLanguage } from "@/lib/i18n/sync";
import { ensureSession } from "@/lib/session";

/**
 * Applies the user's saved language once the session is known, and again
 * when the signed-in user changes. Renders nothing.
 */
export function LanguageSync() {
  const auth = useQuery({ queryKey: ["auth-me"], queryFn: api.authMe, staleTime: 5 * 60_000, retry: false });
  const who = auth.isSuccess ? (auth.data.user?.id ?? "guest") : null;
  useEffect(() => {
    if (who === null) return;
    void ensureSession().finally(() => void syncLanguage());
  }, [who]);
  return null;
}
