import { fetchJSON } from "@/lib/api";
import { ensureSession } from "@/lib/session";

// Forward corporate events calendar (backend: internal/store/calendar.go, internal/events).

export type EventType =
  | "dividend"
  | "rights"
  | "split"
  | "bonus"
  | "agm"
  | "egm"
  | "ipo"
  | "debenture"
  | "results";

export type CalendarScope = "all" | "portfolio" | "watchlist" | "mine";

export interface ForwardEvent {
  id: string;
  type: EventType;
  dateKind: string;
  dateLabel: string;
  date: string;
  time?: string;
  symbol?: string;
  companyCode?: string;
  company: string;
  title: string;
  detail?: string;
  facts?: Record<string, string>;
  /** True for results dates estimated from filing history (never announced by the company). */
  estimated: boolean;
  basis?: string;
  source: string;
  announcementId?: number;
  announcedOn?: string;
}

export interface CalendarSource {
  source: string;
  count: number;
  note: string;
}

export interface CalendarPayload {
  from: string;
  to: string;
  scope: CalendarScope;
  scopeSymbols?: string[];
  types: { key: EventType; label: string }[];
  counts: Partial<Record<EventType, number>>;
  events: ForwardEvent[];
  sources: CalendarSource[];
  notes?: string[];
  asOf: string;
}

export interface CalendarQueryParams {
  from: string;
  to: string;
  types?: EventType[];
  scope?: CalendarScope;
  symbols?: string[];
}

function calendarSearch(q: CalendarQueryParams): string {
  const p = new URLSearchParams({ from: q.from, to: q.to });
  if (q.types && q.types.length > 0) p.set("types", q.types.join(","));
  if (q.scope && q.scope !== "all") p.set("scope", q.scope);
  if (q.symbols && q.symbols.length > 0) p.set("symbols", q.symbols.join(","));
  return p.toString();
}

export async function fetchCalendar(q: CalendarQueryParams): Promise<CalendarPayload> {
  // Personal scopes read the session cookie, which a first-time visitor may not hold yet.
  if (q.scope && q.scope !== "all") await ensureSession();
  return fetchJSON<CalendarPayload>(`/api/v1/calendar/events?${calendarSearch(q)}`);
}

/** Link that downloads the visible calendar as an .ics file. */
export function calendarICSURL(q: CalendarQueryParams): string {
  return `/api/v1/calendar/events.ics?${calendarSearch(q)}`;
}

/** Link that downloads one event as an .ics file. */
export function eventICSURL(id: string): string {
  return `/api/v1/calendar/event.ics?id=${encodeURIComponent(id)}`;
}

export interface CalendarFeed {
  path: string;
  url: string;
  scope: CalendarScope;
  types: EventType[];
  note: string;
}

export function createCalendarFeed(body: { scope: CalendarScope; types: EventType[]; rotate?: boolean }) {
  return fetchJSON<CalendarFeed>("/api/v1/calendar/feed", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}
