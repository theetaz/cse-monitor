// Opens the help panel from anywhere (TopBar "?" button, metric popovers,
// keyboard shortcut). The panel itself lives in components/help/HelpPanel.

export type HelpTab = "guide" | "glossary" | "shortcuts" | "app";

export interface HelpRequest {
  tab?: HelpTab;
  query?: string;
}

const EVENT = "cse:help";

export function openHelp(req: HelpRequest = {}) {
  window.dispatchEvent(new CustomEvent<HelpRequest>(EVENT, { detail: req }));
}

export function onHelpRequest(handler: (req: HelpRequest) => void): () => void {
  const listener = (e: Event) => handler((e as CustomEvent<HelpRequest>).detail ?? {});
  window.addEventListener(EVENT, listener);
  return () => window.removeEventListener(EVENT, listener);
}

const TOUR_EVENT = "cse:tour";

export function startTour() {
  window.dispatchEvent(new Event(TOUR_EVENT));
}

export function onTourRequest(handler: () => void): () => void {
  window.addEventListener(TOUR_EVENT, handler);
  return () => window.removeEventListener(TOUR_EVENT, handler);
}

/** localStorage helpers that never throw (private mode, blocked storage). */
export function readFlag(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function writeFlag(key: string, value: string) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    /* storage unavailable: the flag simply does not persist */
  }
}
