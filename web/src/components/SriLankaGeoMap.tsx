import { useMemo, useState } from "react";
import type { ShockScenario } from "@/lib/api";

interface SriLankaGeoMapProps {
  activeScenario?: ShockScenario;
  onInspectStock: (symbol: string) => void;
}

interface CorridorNode {
  id: string;
  name: string;
  region: string;
  x: number;
  y: number;
  role: string;
  scenarios: string[];
  tickers: string[];
  directionByScenario?: Record<string, "positive" | "negative" | "mixed">;
}

const CORRIDORS: CorridorNode[] = [
  {
    id: "colombo",
    name: "Colombo Port & Financial CBD",
    region: "Western Province",
    x: 112,
    y: 238,
    role: "CSE Banking Core, Port City & Transshipment Hub",
    scenarios: ["political-imf", "fx-shock", "rate-cut", "oil-shipping"],
    tickers: ["JKH.N0000", "COMB.N0000", "HNB.N0000", "SAMP.N0000", "DIAL.N0000"],
    directionByScenario: {
      "political-imf": "negative",
      "fx-shock": "mixed",
      "rate-cut": "positive",
      "oil-shipping": "negative",
    },
  },
  {
    id: "ftz",
    name: "Katunayake & Biyagama Export Belt",
    region: "Gampaha / Western",
    x: 122,
    y: 212,
    role: "Apparel, Gloves, Tyres & USD Export Manufacturing",
    scenarios: ["fx-shock", "oil-shipping", "tariff-trade"],
    tickers: ["TJL.N0000", "MGT.N0000", "HAYL.N0000", "DIPD.N0000"],
    directionByScenario: {
      "fx-shock": "positive",
      "oil-shipping": "negative",
      "tariff-trade": "negative",
    },
  },
  {
    id: "highlands",
    name: "Central Highlands Plantations & Hydro",
    region: "Nuwara Eliya / Kandy",
    x: 168,
    y: 232,
    role: "Ceylon Tea, Rubber Exports & Hydro Power Generation",
    scenarios: ["fx-shock", "weather-agro", "tourism-boom"],
    tickers: ["ELPL.N0000", "KVAL.N0000", "WATA.N0000", "WIND.N0000"],
    directionByScenario: {
      "fx-shock": "positive",
      "weather-agro": "negative",
      "tourism-boom": "positive",
    },
  },
  {
    id: "trincomalee",
    name: "Trincomalee Energy & Tank Farm",
    region: "Eastern Province",
    x: 215,
    y: 128,
    role: "Fuel Storage, Oil Imports & India-Sri Lanka Energy Grid",
    scenarios: ["oil-shipping", "political-imf"],
    tickers: ["LIOC.N0000", "LGL.N0000", "VPEL.N0000"],
    directionByScenario: {
      "oil-shipping": "negative",
      "political-imf": "mixed",
    },
  },
  {
    id: "hambantota",
    name: "Hambantota Deep-Sea Maritime Lane",
    region: "Southern Province",
    x: 205,
    y: 318,
    role: "East-West Indian Ocean Shipping & Bunkering Corridor",
    scenarios: ["oil-shipping", "political-imf", "tourism-boom"],
    tickers: ["JKH.N0000", "LLUB.N0000", "CINS.N0000"],
    directionByScenario: {
      "oil-shipping": "mixed",
      "political-imf": "negative",
      "tourism-boom": "positive",
    },
  },
  {
    id: "south-coast",
    name: "Galle & South Coast Tourism Belt",
    region: "Southern Province",
    x: 146,
    y: 324,
    role: "Resorts, Inbound FX Tourism & Leisure Real Estate",
    scenarios: ["tourism-boom", "fx-shock", "political-imf"],
    tickers: ["AHUN.N0000", "KHL.N0000", "AHPL.N0000", "SERV.N0000"],
    directionByScenario: {
      "tourism-boom": "positive",
      "fx-shock": "positive",
      "political-imf": "negative",
    },
  },
  {
    id: "mannar-north",
    name: "Mannar Wind & Northern Grid",
    region: "Northern Province",
    x: 132,
    y: 88,
    role: "Renewable Wind Power & Regional Grid Interconnect",
    scenarios: ["oil-shipping", "rate-cut"],
    tickers: ["WIND.N0000", "PAP.N0000", "AEL.N0000"],
    directionByScenario: {
      "oil-shipping": "positive",
      "rate-cut": "positive",
    },
  },
];

export function SriLankaGeoMap({ activeScenario, onInspectStock }: SriLankaGeoMapProps) {
  const [selectedId, setSelectedId] = useState<string>("colombo");

  const activeNode = useMemo(
    () => CORRIDORS.find((c) => c.id === selectedId) || CORRIDORS[0],
    [selectedId]
  );

  const scenarioId = activeScenario?.id || "political-imf";

  const nodeTone = (node: CorridorNode) => {
    const dir = node.directionByScenario?.[scenarioId];
    if (dir === "positive") return { fill: "#10b981", ring: "rgba(16,185,129,0.28)", label: "TAILWIND" };
    if (dir === "negative") return { fill: "#f43f5e", ring: "rgba(244,63,94,0.28)", label: "STRESS" };
    if (dir === "mixed") return { fill: "#f59e0b", ring: "rgba(245,158,11,0.28)", label: "EXPOSED" };
    return { fill: "#64748b", ring: "rgba(100,116,139,0.18)", label: "MONITOR" };
  };

  return (
    <div className="grid grid-cols-1 gap-2 border border-border bg-card p-3 lg:grid-cols-[260px_minmax(0,1fr)]">
      {/* Stylized Geographic SVG of Sri Lanka + Shipping Corridor */}
      <div className="relative flex flex-col items-center justify-center border border-border bg-background/80 p-2">
        <div className="mb-1 flex w-full items-center justify-between font-mono text-[9.5px] uppercase text-muted-foreground">
          <span>LKA Geo-Corridor Map</span>
          <span className="text-amber-500">7 Economic Hubs</span>
        </div>

        <svg
          viewBox="40 12 245 365"
          className="h-[255px] w-full max-w-[235px] select-none"
          role="img"
          aria-label="Sri Lanka Economic and Geopolitical Corridor Map"
        >
          {/* Indian Ocean maritime shipping lane arc */}
          <path
            d="M 48 308 Q 160 368 278 332"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.2"
            strokeDasharray="4 4"
            className="text-sky-500/50"
          />
          <text x="54" y="362" className="fill-sky-500/70 font-mono text-[7.5px]">
            INDIAN OCEAN EAST-WEST SHIPPING LANE
          </text>

          {/* Sri Lanka Island Coastline Silhouette */}
          <path
            d="M 142 26
               L 158 32 L 166 48 L 178 68 L 195 92 L 216 118
               L 228 148 L 240 182 L 247 216 L 244 252 L 234 282
               L 216 308 L 196 326 L 166 336 L 140 332 L 122 314
               L 112 284 L 106 250 L 105 212 L 109 175 L 114 140
               L 122 104 L 130 74 L 126 52 L 135 34 Z"
            className="fill-muted/70 stroke-border dark:fill-zinc-900/90 dark:stroke-zinc-700"
            strokeWidth="1.8"
          />

          {/* Internal economic transmission lines from Colombo */}
          {CORRIDORS.filter((c) => c.id !== "colombo").map((c) => (
            <line
              key={c.id}
              x1={112}
              y1={238}
              x2={c.x}
              y2={c.y}
              stroke="currentColor"
              strokeWidth="0.9"
              strokeDasharray="2 3"
              className="text-amber-500/35"
            />
          ))}

          {/* Interactive Corridor Nodes */}
          {CORRIDORS.map((node) => {
            const tone = nodeTone(node);
            const active = node.id === activeNode.id;
            return (
              <g
                key={node.id}
                onClick={() => setSelectedId(node.id)}
                className="cursor-pointer"
              >
                <circle
                  cx={node.x}
                  cy={node.y}
                  r={active ? 14 : 10}
                  fill={tone.ring}
                />
                <circle
                  cx={node.x}
                  cy={node.y}
                  r={active ? 6 : 4.5}
                  fill={tone.fill}
                  stroke={active ? "#ffffff" : "none"}
                  strokeWidth={1.5}
                />
                <text
                  x={node.x + (node.x > 175 ? -6 : 9)}
                  y={node.y + 3}
                  textAnchor={node.x > 175 ? "end" : "start"}
                  className="fill-foreground font-mono text-[8px] font-semibold"
                >
                  {node.id === "colombo"
                    ? "CMB"
                    : node.id === "hambantota"
                      ? "HRI"
                      : node.id === "trincomalee"
                        ? "TRR"
                        : node.id === "highlands"
                          ? "TEA"
                          : node.id === "south-coast"
                            ? "TOUR"
                            : node.id === "ftz"
                              ? "FTZ"
                              : "WIND"}
                </text>
              </g>
            );
          })}
        </svg>

        <div className="mt-1 flex w-full items-center justify-center gap-3 font-mono text-[9px] text-muted-foreground">
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-emerald-500" /> Tailwind
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-amber-500" /> Exposed
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-rose-500" /> Stress
          </span>
        </div>
      </div>

      {/* Selected Corridor Intelligence Panel */}
      <div className="flex flex-col justify-between gap-2.5 border border-border bg-background/60 p-3">
        <div>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <span className="font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
                {activeNode.region} · Corridor Transmission
              </span>
              <h3 className="text-sm font-bold text-foreground">{activeNode.name}</h3>
            </div>
            <span
              className="border px-2 py-0.5 font-mono text-[10px] font-semibold"
              style={{
                borderColor: nodeTone(activeNode).fill,
                color: nodeTone(activeNode).fill,
                backgroundColor: nodeTone(activeNode).ring,
              }}
            >
              {nodeTone(activeNode).label}
            </span>
          </div>

          <p className="mt-1 text-xs text-muted-foreground">{activeNode.role}</p>

          {/* Corridor selector chips */}
          <div className="mt-2.5 flex flex-wrap gap-1">
            {CORRIDORS.map((c) => {
              const t = nodeTone(c);
              return (
                <button
                  key={c.id}
                  type="button"
                  onClick={() => setSelectedId(c.id)}
                  className={`inline-flex items-center gap-1.5 border px-2 py-0.5 font-mono text-[10px] transition-colors ${
                    c.id === activeNode.id
                      ? "border-amber-500/60 bg-amber-500/15 font-semibold text-foreground"
                      : "border-border text-muted-foreground hover:text-foreground"
                  }`}
                >
                  <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: t.fill }} />
                  {c.name.split(" ")[0]}
                </button>
              );
            })}
          </div>
        </div>

        {/* Linked CSE Tickers */}
        <div className="border-t border-border pt-2.5">
          <div className="mb-1.5 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
            Direct CSE Equities Exposed to {activeNode.name} (Click to Inspect Profile)
          </div>
          <div className="flex flex-wrap gap-1.5">
            {activeNode.tickers.map((sym) => (
              <button
                key={sym}
                type="button"
                onClick={() => onInspectStock(sym)}
                className="border border-border bg-card px-2.5 py-1 font-mono text-[11px] font-semibold text-amber-600 transition-colors hover:border-amber-500 hover:bg-amber-500/10 dark:text-amber-400"
              >
                {sym.split(".")[0]} →
              </button>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
