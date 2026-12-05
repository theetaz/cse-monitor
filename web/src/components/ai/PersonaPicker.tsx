import { useQuery } from "@tanstack/react-query";
import { personasApi, type Persona } from "@/lib/api/personas";
import { cn } from "@/lib/utils";

// Persona agents (I8): the picker used by the market chat, the per-stock chat and the persona
// desk. "" is the general research assistant.

export function usePersonas() {
  return useQuery({ queryKey: ["ai-personas"], queryFn: personasApi.list, staleTime: 60 * 60_000 });
}

/** The persona with this id, if the list is loaded. */
export function usePersona(id: string | undefined): Persona | undefined {
  const q = usePersonas();
  return id ? q.data?.personas.find((p) => p.id === id) : undefined;
}

/** Compact persona select for chat headers. */
export function PersonaSelect({
  value,
  onChange,
  disabled,
  className,
}: {
  value: string;
  onChange: (id: string) => void;
  disabled?: boolean;
  className?: string;
}) {
  const q = usePersonas();
  const personas = q.data?.personas ?? [];
  const current = personas.find((p) => p.id === value);
  return (
    <select
      value={current ? value : ""}
      onChange={(e) => onChange(e.target.value)}
      disabled={disabled || q.isLoading}
      title={current ? `${current.name}: ${current.description}` : "General research assistant: every tool, no specialist focus"}
      aria-label="Persona agent"
      className={cn(
        "h-[22px] border border-border bg-card px-1 font-mono text-[9.5px] text-foreground outline-none focus:border-sky-500 disabled:opacity-60",
        className
      )}
    >
      <option value="">{q.isError ? "General (personas unavailable)" : "General assistant"}</option>
      {personas.map((p) => (
        <option key={p.id} value={p.id}>
          {p.name}
        </option>
      ))}
    </select>
  );
}

/** Suggested questions for the persona ({sym} replaced in a stock chat). */
export function personaSuggestions(p: Persona | undefined, fallback: string[], symbol?: string): string[] {
  if (!p) return fallback;
  if (symbol) {
    const short = symbol.replace(/\.N0000$/, "");
    return p.stockSuggestions.map((s) => s.replaceAll("{sym}", short));
  }
  return p.suggestions;
}
