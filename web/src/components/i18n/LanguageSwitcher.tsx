import { useCallback, useState } from "react";
import { Check, Languages } from "lucide-react";
import { Popover } from "@/components/watchlist/Popover";
import { LANGUAGES, useLang, useT, type Lang } from "@/lib/i18n";
import { chooseLanguage, type SaveTarget } from "@/lib/i18n/sync";
import { cn } from "@/lib/utils";

function useChoose() {
  const [saved, setSaved] = useState<SaveTarget | null>(null);
  const choose = useCallback(async (lang: Lang) => {
    setSaved(null);
    setSaved(await chooseLanguage(lang));
  }, []);
  return { saved, choose };
}

function BetaTag({ className }: { className?: string }) {
  const t = useT();
  return (
    <span
      className={cn(
        "rounded-[2px] border border-amber-500/40 bg-amber-500/10 px-1 font-mono text-[8.5px] font-semibold uppercase leading-[13px] text-amber-600 dark:text-amber-400",
        className
      )}
    >
      {t("shell.language.beta")}
    </span>
  );
}

function LanguageList({ onPicked }: { onPicked?: () => void }) {
  const t = useT();
  const lang = useLang();
  const { saved, choose } = useChoose();
  return (
    <div className="space-y-1">
      <div role="radiogroup" aria-label={t("shell.language.title")} className="flex flex-col">
        {LANGUAGES.map((l) => (
          <button
            key={l.id}
            type="button"
            role="radio"
            aria-checked={lang === l.id}
            lang={l.id}
            onClick={() => {
              void choose(l.id);
              onPicked?.();
            }}
            className={cn(
              "flex items-center gap-2 px-2 py-1.5 text-left text-[12px] hover:bg-accent",
              lang === l.id ? "text-foreground" : "text-muted-foreground"
            )}
          >
            <Check className={cn("h-3 w-3 shrink-0 text-primary", lang === l.id ? "opacity-100" : "opacity-0")} />
            <span className="font-medium">{l.native}</span>
            {l.id !== "en" && <span className="text-[10.5px] text-muted-foreground">{l.english}</span>}
            {l.beta && <BetaTag className="ml-auto" />}
          </button>
        ))}
      </div>
      {saved && !onPicked && (
        <p className="px-2 text-[10.5px] text-emerald-600 dark:text-emerald-400">
          {saved === "account" ? t("shell.language.saved") : t("shell.language.savedLocal")}
        </p>
      )}
      <p className="px-2 pb-1 text-[10.5px] leading-snug text-muted-foreground">{t("shell.language.betaNote")}</p>
    </div>
  );
}

/** Compact language menu for the top bar. */
export function LanguageSwitcher() {
  const t = useT();
  const lang = useLang();
  const [open, setOpen] = useState(false);
  const info = LANGUAGES.find((l) => l.id === lang) ?? LANGUAGES[0];
  return (
    <div className="relative" data-tour="language">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-label={t("shell.language.title")}
        title={t("shell.language.title")}
        className="inline-flex h-5 items-center gap-1 rounded-[2px] border border-input bg-background px-1.5 text-[10px] font-semibold text-muted-foreground hover:text-foreground cursor-pointer"
      >
        <Languages className="h-2.5 w-2.5 shrink-0" />
        <span className={cn("hidden sm:inline", lang === "en" && "font-mono")}>{info.code}</span>
      </button>
      <Popover open={open} onClose={() => setOpen(false)} className="w-64 py-1">
        <div className="px-2 pb-1 pt-0.5 font-mono text-[10px] font-bold uppercase tracking-wider text-primary">
          {t("shell.language.title")}
        </div>
        <LanguageList onPicked={() => setOpen(false)} />
      </Popover>
    </div>
  );
}

/** Inline language settings (help panel). */
export function LanguageSettings() {
  return <LanguageList />;
}
