// Keyboard shortcut map (row U10). Every action has a default combination
// that a user may remap; overrides are saved per user on the server
// (backend/internal/workspace/shortcuts.go validates them with the same
// rules as here).
//
// Combination syntax: modifiers then a key joined by "+", modifiers in the
// order Mod, Ctrl, Alt, Shift. Mod is Cmd on macOS and Ctrl elsewhere.
// Letters are lower case ("Shift+s"), digits are the digit row ("Shift+1"),
// punctuation is the character typed ("?", "["), named keys use the
// KeyboardEvent.key name ("ArrowDown").
import { DESKS } from "@/components/DeskRail";

export type ShortcutGroup = "Navigation" | "Stock" | "Panes and layouts" | "Actions";

export interface ShortcutAction {
  id: string;
  label: string;
  group: ShortcutGroup;
  defaultCombo: string;
}

const deskKeys = ["1", "2", "3", "4", "5", "6", "7", "8", "9", "0"];

export const SHORTCUT_ACTIONS: ShortcutAction[] = [
  ...DESKS.slice(0, 10).map((d, i) => ({
    id: `desk.${i + 1}`,
    label: `Open the ${d.label} desk (${d.code})`,
    group: "Navigation" as const,
    defaultCombo: deskKeys[i],
  })),
  { id: "go.command", label: "Symbol or desk code entry (type JKH, JKH FA, ECST …)", group: "Navigation", defaultCombo: ";" },
  { id: "desk.back", label: "Back to the previous desk", group: "Navigation", defaultCombo: "Backspace" },
  { id: "stock.next", label: "Next stock in the list", group: "Stock", defaultCombo: "]" },
  { id: "stock.prev", label: "Previous stock in the list", group: "Stock", defaultCombo: "[" },
  { id: "profile.summary", label: "Open the stock profile", group: "Stock", defaultCombo: "p" },
  { id: "profile.charts", label: "Open the chart tab", group: "Stock", defaultCombo: "c" },
  { id: "profile.financials", label: "Open the financials tab", group: "Stock", defaultCombo: "f" },
  { id: "profile.valuation", label: "Open the valuation tab", group: "Stock", defaultCombo: "v" },
  { id: "profile.shareholders", label: "Open the ownership tab", group: "Stock", defaultCombo: "o" },
  { id: "watchlist.toggle", label: "Add to or remove from the watchlist", group: "Stock", defaultCombo: "w" },
  { id: "alert.create", label: "Create an alert for the stock", group: "Stock", defaultCombo: "a" },
  { id: "report.tearsheet", label: "Download the stock's tear-sheet PDF", group: "Stock", defaultCombo: "Shift+r" },
  { id: "panes.toggle", label: "Show or hide the side panels (Markets desk)", group: "Panes and layouts", defaultCombo: "\\" },
  { id: "ticker.toggle", label: "Show or hide the scrolling ticker tape", group: "Panes and layouts", defaultCombo: "Shift+t" },
  { id: "multiview.cycle", label: "Next multi-view grid", group: "Panes and layouts", defaultCombo: "m" },
  { id: "layout.menu", label: "Open the layouts menu", group: "Panes and layouts", defaultCombo: "l" },
  { id: "layout.saveAs", label: "Save the workspace as a new layout", group: "Panes and layouts", defaultCombo: "Shift+s" },
  ...[1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) => ({
    id: `layout.${n}`,
    label: `Switch to layout ${n}`,
    group: "Panes and layouts" as const,
    defaultCombo: `Shift+${n}`,
  })),
  { id: "dashboard.edit", label: "Edit the dashboard (Dashboard desk)", group: "Panes and layouts", defaultCombo: "e" },
  { id: "theme.toggle", label: "Switch light and dark theme", group: "Actions", defaultCombo: "t" },
  { id: "help.shortcuts", label: "Show keyboard shortcuts", group: "Actions", defaultCombo: "?" },
  { id: "help.open", label: "Open help and glossary", group: "Actions", defaultCombo: "h" },
];

/** Built-in keys that cannot be remapped. */
export const FIXED_SHORTCUTS: { combo: string; label: string }[] = [
  { combo: "Mod+k", label: "Command palette: search a symbol, company, sector or desk" },
  { combo: "/", label: "Focus search (command palette)" },
  { combo: "Escape", label: "Close a dialog, menu or panel" },
  { combo: "Enter", label: "Run the command typed in symbol entry" },
];

/** Browser and operating-system combinations that may not be bound. */
export const RESERVED: Record<string, string> = {
  "Mod+t": "new tab", "Mod+Shift+t": "reopen tab", "Mod+w": "close tab", "Mod+Shift+w": "close window",
  "Mod+n": "new window", "Mod+Shift+n": "private window", "Mod+q": "quit", "Mod+r": "reload",
  "Mod+Shift+r": "hard reload", "Mod+l": "address bar", "Mod+p": "print", "Mod+s": "save page",
  "Mod+f": "find", "Mod+g": "find next", "Mod+d": "bookmark", "Mod+h": "history", "Mod+j": "downloads",
  "Mod+o": "open file", "Mod+u": "view source", "Mod+=": "zoom in", "Mod+-": "zoom out", "Mod+0": "reset zoom",
  "Mod+c": "copy", "Mod+v": "paste", "Mod+x": "cut", "Mod+a": "select all", "Mod+z": "undo",
  "Mod+Shift+z": "redo", "Mod+y": "redo", "Mod+Shift+i": "developer tools", "Mod+Shift+j": "console",
  "Mod+Shift+c": "inspect element", "Mod+Shift+Delete": "clear browsing data", "Mod+Shift+b": "bookmarks bar",
  "Alt+ArrowLeft": "back", "Alt+ArrowRight": "forward", "Alt+d": "address bar", "Alt+f": "browser menu",
  "Alt+e": "browser menu", "Alt+Home": "home page", F1: "help", Escape: "closes dialogs", "'": "quick find (Firefox)",
  Tab: "focus", "Shift+Tab": "focus", Enter: "activate", Space: "scroll", "Shift+Space": "scroll", F5: "reload",
  F11: "full screen", F12: "developer tools", "Ctrl+Tab": "next tab", "Ctrl+Shift+Tab": "previous tab", "Mod+Tab": "switch app",
  "Mod+k": "command palette", "/": "search",
  ...Object.fromEntries([1, 2, 3, 4, 5, 6, 7, 8, 9].flatMap((d) => [[`Mod+${d}`, "switch tab"], [`Ctrl+${d}`, "switch tab"]])),
};

export const isMac = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

const NAMED = new Set([
  "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "PageUp", "PageDown", "Home", "End", "Backspace", "Delete",
  "Insert", "Escape", "Enter", "Tab", "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12",
]);
const PUNCT = "`-=[]\\;,./?!@#$%^&*()_+{}|:<>~\"'";

function canonical(mods: { mod: boolean; ctrl: boolean; alt: boolean; shift: boolean }, key: string): string {
  const parts: string[] = [];
  if (mods.mod) parts.push("Mod");
  if (mods.ctrl) parts.push("Ctrl");
  if (mods.alt) parts.push("Alt");
  if (mods.shift) parts.push("Shift");
  parts.push(key);
  return parts.join("+");
}

/** Canonical spelling of a typed combination, or null when it cannot be bound. */
export function normalizeCombo(raw: string): string | null {
  const s = raw.trim();
  if (!s) return null;
  let parts: string[];
  if (s === "+") parts = ["+"];
  else if (s.endsWith("++")) parts = [...s.slice(0, -2).split("+"), "+"];
  else parts = s.split("+");
  let key = parts[parts.length - 1];
  const mods = { mod: false, ctrl: false, alt: false, shift: false };
  for (const m of parts.slice(0, -1)) {
    switch (m.toLowerCase()) {
      case "mod":
      case "cmd":
      case "meta":
        mods.mod = true;
        break;
      case "ctrl":
      case "control":
        mods.ctrl = true;
        break;
      case "alt":
      case "option":
        mods.alt = true;
        break;
      case "shift":
        mods.shift = true;
        break;
      default:
        return null;
    }
  }
  if (/^[A-Z]$/.test(key)) {
    key = key.toLowerCase();
    mods.shift = true;
  } else if (/^[a-z0-9]$/.test(key)) {
    // as is
  } else if (key.length === 1 && PUNCT.includes(key)) {
    mods.shift = false;
  } else if (key.toLowerCase() === "space" || key === " ") {
    key = "Space";
  } else if (!NAMED.has(key)) {
    return null;
  }
  return canonical(mods, key);
}

/** The combination a keyboard event represents, in canonical spelling. */
export function comboFromEvent(e: KeyboardEvent): string | null {
  if (["Shift", "Control", "Alt", "Meta", "CapsLock", "Dead", "Unidentified"].includes(e.key)) return null;
  const mods = {
    mod: isMac ? e.metaKey : e.ctrlKey,
    ctrl: isMac ? e.ctrlKey : false,
    alt: e.altKey,
    shift: e.shiftKey,
  };
  let key: string;
  if (/^Key[A-Z]$/.test(e.code)) key = e.code.slice(3).toLowerCase();
  else if (/^Digit[0-9]$/.test(e.code)) key = e.code.slice(5);
  else if (e.key === " ") key = "Space";
  else if (e.key.length === 1) {
    key = e.key;
    if (PUNCT.includes(key)) mods.shift = false;
  } else if (NAMED.has(e.key)) key = e.key;
  else return null;
  return canonical(mods, key);
}

/** Why a combination cannot be bound, or null when it can. */
export function comboProblem(combo: string): string | null {
  const c = normalizeCombo(combo);
  if (!c) return "not a key combination this terminal understands";
  if (RESERVED[c]) return `reserved by the browser or the terminal (${RESERVED[c]})`;
  return null;
}

/** Effective bindings: defaults with user overrides ("" unbinds). */
export function effectiveBindings(overrides: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const a of SHORTCUT_ACTIONS) {
    out[a.id] = a.id in overrides ? overrides[a.id] : a.defaultCombo;
  }
  return out;
}

/** Overrides that differ from the defaults, for saving. */
export function diffFromDefaults(bindings: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const a of SHORTCUT_ACTIONS) {
    const b = bindings[a.id] ?? a.defaultCombo;
    if (b !== a.defaultCombo) out[a.id] = b;
  }
  return out;
}

/** Action ids sharing a combination with another action. */
export function conflicts(bindings: Record<string, string>): Map<string, string[]> {
  const byCombo = new Map<string, string[]>();
  for (const [id, combo] of Object.entries(bindings)) {
    if (!combo) continue;
    byCombo.set(combo, [...(byCombo.get(combo) ?? []), id]);
  }
  return new Map([...byCombo].filter(([, ids]) => ids.length > 1));
}

/** Human-readable label of a combination for the current platform. */
export function prettyCombo(combo: string): string {
  if (!combo) return "unbound";
  return combo
    .split(/\+(?=.)/)
    .map((p) => {
      switch (p) {
        case "Mod":
          return isMac ? "⌘" : "Ctrl";
        case "Ctrl":
          return isMac ? "⌃" : "Ctrl";
        case "Alt":
          return isMac ? "⌥" : "Alt";
        case "Shift":
          return "Shift";
        case "ArrowUp":
          return "↑";
        case "ArrowDown":
          return "↓";
        case "ArrowLeft":
          return "←";
        case "ArrowRight":
          return "→";
        case "Backspace":
          return "⌫";
        case "Escape":
          return "Esc";
        default:
          return p.length === 1 ? p.toUpperCase() : p;
      }
    })
    .join(" + ");
}

/** True when the event target is a text field, where plain keys must type. */
export function isTypingTarget(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null;
  if (!el || !el.tagName) return false;
  const tag = el.tagName;
  if (tag === "TEXTAREA" || tag === "SELECT" || el.isContentEditable) return true;
  if (tag === "INPUT") {
    const type = (el as HTMLInputElement).type;
    return !["checkbox", "radio", "button", "submit", "reset", "range", "color", "file"].includes(type);
  }
  return false;
}
