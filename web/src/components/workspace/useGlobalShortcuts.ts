import { useEffect, useRef } from "react";
import { comboFromEvent, isTypingTarget } from "@/lib/workspace/shortcuts";

/**
 * Dispatches the bound shortcut actions. Plain keys are ignored while a text
 * field has focus; combinations with Cmd/Ctrl still work there. Handlers for
 * unbound or unknown actions are skipped.
 */
export function useGlobalShortcuts(bindings: Record<string, string>, handlers: Record<string, () => void>, enabled = true) {
  const ref = useRef(handlers);
  ref.current = handlers;
  useEffect(() => {
    if (!enabled) return;
    const byCombo = new Map<string, string>();
    for (const [id, combo] of Object.entries(bindings)) if (combo) byCombo.set(combo, id);
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing) return;
      const combo = comboFromEvent(e);
      if (!combo) return;
      // Holding a key repeats only the next / previous stock actions.
      if (e.repeat && !(byCombo.get(combo) ?? "").startsWith("stock.")) return;
      if (isTypingTarget(e.target) && !combo.startsWith("Mod+")) return;
      // Leave keys to open dialogs (menus, palettes) except the overlay toggles.
      if (document.querySelector('[aria-modal="true"]')) return;
      const id = byCombo.get(combo);
      const fn = id ? ref.current[id] : undefined;
      if (!fn) return;
      e.preventDefault();
      fn();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [bindings, enabled]);
}
