import { fetchJSON } from "@/lib/api";
import type { LLMConfig } from "@/lib/llmConfig";
import type { BriefSummary } from "@/lib/api/agents";

// Persona agents and AI portfolio diversification (roadmap 4.5, matrix I8 and I11; backend
// internal/api/ai_personas_handlers.go, internal/agent/personas.go, internal/diversify).

export interface Persona {
  id: string;
  name: string;
  tag: string;
  description: string;
  tools: string[];
  template: string[];
  suggestions: string[];
  stockSuggestions: string[];
}

export interface PersonasView {
  personas: Persona[];
  general: { id: string; name: string; tag: string; description: string };
  note: string;
}

export interface DivBucket {
  key: string;
  label: string;
  value: number;
  weight: number;
  count: number;
  symbols: string[];
}

export interface DivPosition {
  symbol: string;
  name?: string;
  marketValue: number;
  weight: number;
  sector?: string;
  officialSector: boolean;
  activities?: string;
  activitiesSource?: string;
  fxImpact: number | null;
  fxSectorLevel?: boolean;
  fxLowConfidence?: boolean;
  fxReason?: string;
}

export interface DivFlag {
  level: "high" | "watch" | "info";
  code: string;
  message: string;
}

export interface DiversificationReport {
  title: string;
  asOf: string;
  marketValue: number;
  holdings: DivPosition[];
  sectors: DivBucket[];
  segments: {
    basis: "segments" | "sector_and_activities";
    note: string;
    coveredPct: number;
    lines: { symbol: string; name?: string; sector: string; weight: number; activities?: string; source?: string; missing?: string }[];
  };
  fx: {
    shockPct: number;
    measured: boolean;
    reason?: string;
    impactPct: number | null;
    impactLkr: number | null;
    coveredPct: number;
    sectorLevelPct: number;
    buckets: DivBucket[];
    basis?: string;
    positions: DivPosition[];
  };
  concentration: {
    holdings: number;
    largest: string;
    top1: number;
    top3: number;
    top5: number;
    hhi: number;
    effectiveN: number;
    sectors: number;
    largestSector: string;
    topSector: number;
    sectorHhi: number;
    effectiveSectors: number;
  };
  flags: DivFlag[];
  excluded?: string[];
  basis: string[];
  label: string;
  disclaimer: string;
  portfolioId: number;
  portfolios: { id: number; name: string }[];
  warnings?: string[];
}

const PERSONA_KEY = "cse-ai-persona";

/** The persona last chosen in this browser ("" = general assistant). */
export function loadPersona(): string {
  try {
    return localStorage.getItem(PERSONA_KEY) ?? "";
  } catch {
    return "";
  }
}

export function savePersona(id: string) {
  try {
    localStorage.setItem(PERSONA_KEY, id);
  } catch {
    // storage unavailable
  }
}

export const personasApi = {
  list: () => fetchJSON<PersonasView>("/api/v1/ai/personas"),
  diversification: (portfolio: number | "all") =>
    fetchJSON<DiversificationReport>(`/api/v1/ai/diversification?portfolio=${portfolio}`),
  diversificationAI: (portfolio: number | "all", llm: LLMConfig) =>
    fetchJSON<{ report: DiversificationReport; summary: BriefSummary }>("/api/v1/ai/diversification", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ portfolio: String(portfolio), llm }),
    }),
};
