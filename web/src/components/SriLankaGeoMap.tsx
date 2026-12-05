import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { Anchor, Compass, Layers, Radio, RotateCcw } from "lucide-react";
import type { ShockScenario, StockQuote } from "@/lib/api";
import { TickerLink } from "@/components/TickerLink";
import { formatPct, formatPrice } from "@/lib/format";
import { studiesApi, type Impact } from "@/lib/api/studies";

interface SriLankaGeoMapProps {
  activeScenario?: ShockScenario;
  stocks?: StockQuote[];
  onInspectStock: (symbol: string) => void;
}

interface CorridorHub {
  id: string;
  code: string;
  name: string;
  province: string;
  lat: number;
  lng: number;
  category: string;
  role: string;
  transmissionChannel: string;
  fxSensitivity: string;
  /**
   * Editorial mapping of listed companies with operations tied to the hub
   * (not sourced from data). Companies whose registered office is in the
   * hub's districts come from the CSE company profiles instead.
   */
  tickers: string[];
}

interface HubTone {
  hex: string;
  bg: string;
  label: string;
  impact: number | null;
  basis: string;
}

const SRI_LANKA_CENTER: [number, number] = [7.8731, 80.7718];
const SRI_LANKA_ZOOM = 7;

const CORRIDORS: CorridorHub[] = [
  {
    id: "colombo",
    code: "CMB",
    name: "Colombo Port, Port City & Financial CBD",
    province: "Western Province",
    lat: 6.9344,
    lng: 79.8428,
    category: "Sovereign & Financial Core",
    role: "South Asia's primary deep-water transshipment port, CSE banking core, and Port City SEZ.",
    transmissionChannel: "IMF EFF reviews, CBSL OPR/T-Bill yields, foreign portfolio flows, and container throughput.",
    fxSensitivity: "High (USD port tariffs + sovereign Eurobond spreads)",
    tickers: ["JKH.N0000", "COMB.N0000", "HNB.N0000", "SAMP.N0000", "DIAL.N0000"],
  },
  {
    id: "katunayake",
    code: "FTZ",
    name: "Katunayake & Biyagama Export Belt",
    province: "Western / Gampaha",
    lat: 7.1699,
    lng: 79.8883,
    category: "USD Export Manufacturing",
    role: "Apparel, industrial rubber gloves, tyres, and electronics export processing zones.",
    transmissionChannel: "US/EU retail demand, GSP+ tariff policy, USD/LKR conversion gains, and freight costs.",
    fxSensitivity: "Net USD Earner (LKR depreciation tailwind)",
    tickers: ["TJL.N0000", "MGT.N0000", "HAYL.N0000", "DIPD.N0000", "HEXP.N0000"],
  },
  {
    id: "hambantota",
    code: "HRI",
    name: "Hambantota Deep-Sea Port & Maritime Lane",
    province: "Southern Province",
    lat: 6.1246,
    lng: 81.1185,
    category: "Indian Ocean Chokepoint",
    role: "10 nautical miles from the main Suez–Malacca shipping lane; RoRo transshipment & marine bunkering.",
    transmissionChannel: "Red Sea / Middle East rerouting, RoRo vessel volumes, and bunkering fuel margins.",
    fxSensitivity: "USD Maritime Services & Logistics",
    tickers: ["JKH.N0000", "LLUB.N0000", "CINS.N0000", "EXPO.N0000"],
  },
  {
    id: "trincomalee",
    code: "TRR",
    name: "Trincomalee Energy & Oil Tank Farm",
    province: "Eastern Province",
    lat: 8.5874,
    lng: 81.2152,
    category: "Energy & Fuel Security",
    role: "Strategic natural deep-water harbour, 99-tank oil storage complex, and India–Sri Lanka energy link.",
    transmissionChannel: "Brent crude oil spikes, CEB/CPC import bills, retail fuel pricing formula, and power tariffs.",
    fxSensitivity: "USD Energy Import Exposure",
    tickers: ["LIOC.N0000", "LGL.N0000", "VPEL.N0000", "PAP.N0000"],
  },
  {
    id: "highlands",
    code: "TEA",
    name: "Central Highlands Plantations & Hydro Grid",
    province: "Central / Uva",
    lat: 6.9708,
    lng: 80.7829,
    category: "Agro-Exports & Hydro Power",
    role: "Ceylon high-grown tea estates, rubber plantations, and Mahaweli/Laxapana hydro reservoirs.",
    transmissionChannel: "Colombo tea auction USD prices, monsoon rainfall levels, fertilizer costs, and estate wages.",
    fxSensitivity: "Net USD Exporter (Auction prices in USD)",
    tickers: ["ELPL.N0000", "KVAL.N0000", "WATA.N0000", "NAMU.N0000", "WIND.N0000"],
  },
  {
    id: "galle",
    code: "GLS",
    name: "Galle & South Coast Tourism Belt",
    province: "Southern Province",
    lat: 6.0329,
    lng: 80.2168,
    category: "Inbound Tourism & FX",
    role: "Flagship beach resorts, heritage hospitality, and peak European/Indian winter tourist inflows.",
    transmissionChannel: "Monthly SLTDA arrivals, ADR room rates in USD, aviation seat capacity, and travel advisories.",
    fxSensitivity: "High USD Revenue Inflow",
    tickers: ["AHUN.N0000", "KHL.N0000", "AHPL.N0000", "SERV.N0000", "JETW.N0000"],
  },
  {
    id: "mannar",
    code: "MNR",
    name: "Mannar Wind Power & Palk Strait",
    province: "Northern Province",
    lat: 8.981,
    lng: 79.9044,
    category: "Renewables & Grid",
    role: "Sri Lanka's highest wind-density corridor (~100MW+ utility wind farms) and India-LKA HVDC link.",
    transmissionChannel: "CEB renewable PPA settlement speed, domestic interest rates, and thermal fuel substitution.",
    fxSensitivity: "Domestic LKR PPA / Lower Oil Import Need",
    tickers: ["WIND.N0000", "VPEL.N0000", "PAP.N0000", "AEL.N0000"],
  },
  {
    id: "jaffna",
    code: "JAF",
    name: "Jaffna & Northern Infrastructure Corridor",
    province: "Northern Province",
    lat: 9.6615,
    lng: 80.0255,
    category: "Regional Credit & Construction",
    role: "Diaspora remittance hub, northern highway/port connectivity, and regional SME banking growth.",
    transmissionChannel: "Remittance inflows, public capex budgets, cement/steel demand, and regional retail credit.",
    fxSensitivity: "Diaspora FX Remittances",
    tickers: ["AEL.N0000", "TKYO.N0000", "COMB.N0000", "HNB.N0000"],
  },
];

// Real Indian Ocean East-West Maritime Trade Corridor passing south of Sri Lanka
const SHIPPING_LANE_COORDS: [number, number][] = [
  [6.95, 76.2],
  [6.7, 78.2],
  [6.9344, 79.8428], // Colombo Port approach
  [5.72, 80.35], // Dondra Head shipping lane
  [5.85, 81.35], // Off Hambantota
  [6.1246, 81.1185], // Hambantota spur
  [5.85, 81.35],
  [6.1, 84.5], // Toward Malacca Strait
];

export function SriLankaGeoMap({
  activeScenario,
  stocks = [],
  onInspectStock,
}: SriLankaGeoMapProps) {
  const mapElRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<L.Map | null>(null);
  const tileGroupRef = useRef<L.LayerGroup | null>(null);
  const overlayLayerRef = useRef<L.LayerGroup | null>(null);

  const [selectedId, setSelectedId] = useState<string>("colombo");
  const [showLanes, setShowLanes] = useState(true);
  const [showLinks, setShowLinks] = useState(true);
  const [isDark, setIsDark] = useState(() =>
    typeof document !== "undefined" ? document.documentElement.classList.contains("dark") : true
  );

  // Pop-out and multi-view maps have no scenario picker: use the drawdown preset.
  const scenarioId = activeScenario?.id || "market-drawdown";
  // Engine impacts for every stock under the active preset (MA16) and
  // registered offices by hub (MA17).
  const scenarioQuery = useQuery({
    queryKey: ["scenario", scenarioId, undefined],
    queryFn: () => studiesApi.scenario({ preset: scenarioId }),
    enabled: scenarioId !== "",
    staleTime: 10 * 60_000,
    retry: false,
  });
  const locationsQuery = useQuery({ queryKey: ["company-locations"], queryFn: studiesApi.companyLocations, staleTime: 30 * 60_000, retry: false });
  const impactBySymbol = useMemo(() => {
    const m = new Map<string, Impact>();
    for (const x of scenarioQuery.data?.stocks ?? []) m.set(x.code.toUpperCase(), x);
    return m;
  }, [scenarioQuery.data]);
  const officeTickers = useMemo(() => {
    const m = new Map<string, string[]>();
    for (const c of locationsQuery.data?.companies ?? []) {
      if (!c.hub || !c.symbol) continue;
      m.set(c.hub, [...(m.get(c.hub) ?? []), c.symbol]);
    }
    return m;
  }, [locationsQuery.data]);

  const activeHub = useMemo(
    () => CORRIDORS.find((c) => c.id === selectedId) || CORRIDORS[0],
    [selectedId]
  );

  const stockMap = useMemo(() => {
    const m = new Map<string, StockQuote>();
    for (const s of stocks) {
      m.set(s.symbol.toUpperCase(), s);
    }
    return m;
  }, [stocks]);

  useEffect(() => {
    if (typeof document === "undefined") return;
    const obs = new MutationObserver(() => {
      setIsDark(document.documentElement.classList.contains("dark"));
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  }, []);

  // Hub tone = average modelled impact of its linked companies: those with a
  // registered office in the hub when at least three are measured, else the
  // editorial list. Grey when nothing is measured.
  const toneFor = useCallback(
    (hub: CorridorHub): HubTone => {
      const avg = (syms: string[]) => {
        const vals = syms.map((x) => impactBySymbol.get(x.toUpperCase())?.impact).filter((v): v is number => typeof v === "number");
        return { n: vals.length, mean: vals.length ? vals.reduce((a, b) => a + b, 0) / vals.length : null };
      };
      const office = avg(officeTickers.get(hub.id) ?? []);
      const edit = avg(hub.tickers);
      const use = office.n >= 3 ? office : edit;
      const basis =
        use.n === 0
          ? "no linked company has a modelled impact"
          : `average modelled impact of ${use.n} ${use === office ? "companies with a registered office here" : "editorially mapped companies"}`;
      const v = use.mean;
      if (v === null) return { hex: "#94a3b8", bg: "rgba(148,163,184,0.16)", label: "NOT MEASURED", impact: null, basis };
      if (v >= 0.25) return { hex: "#10b981", bg: "rgba(16,185,129,0.16)", label: "TAILWIND", impact: v, basis };
      if (v <= -0.25) return { hex: "#f43f5e", bg: "rgba(244,63,94,0.16)", label: "STRESS", impact: v, basis };
      return { hex: "#f59e0b", bg: "rgba(245,158,11,0.16)", label: "EXPOSED", impact: v, basis };
    },
    [impactBySymbol, officeTickers],
  );

  // Initialize real Leaflet map once
  useEffect(() => {
    const el = mapElRef.current;
    if (!el || mapRef.current) return;

    const map = L.map(el, {
      center: SRI_LANKA_CENTER,
      zoom: SRI_LANKA_ZOOM,
      minZoom: 6,
      maxZoom: 12,
      zoomControl: true,
      attributionControl: false,
      scrollWheelZoom: false,
    });

    mapRef.current = map;
    tileGroupRef.current = L.layerGroup().addTo(map);
    overlayLayerRef.current = L.layerGroup().addTo(map);

    const ro = new ResizeObserver(() => {
      map.invalidateSize();
    });
    ro.observe(el);

    return () => {
      ro.disconnect();
      map.remove();
      mapRef.current = null;
      tileGroupRef.current = null;
      overlayLayerRef.current = null;
    };
  }, []);

  // Swap zero-API-key Esri Dark Gray / Light Gray + Labels basemap tiles cleanly on theme toggle
  useEffect(() => {
    const tileGroup = tileGroupRef.current;
    if (!tileGroup) return;

    tileGroup.clearLayers();
    if (isDark) {
      L.tileLayer(
        "https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}",
        { maxZoom: 16 }
      ).addTo(tileGroup);
      L.tileLayer(
        "https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Reference/MapServer/tile/{z}/{y}/{x}",
        { maxZoom: 16, opacity: 0.85 }
      ).addTo(tileGroup);
    } else {
      L.tileLayer(
        "https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}",
        { maxZoom: 16 }
      ).addTo(tileGroup);
    }
  }, [isDark]);

  // Render corridors, maritime shipping lane, and interactive markers whenever scenario/selection changes
  useEffect(() => {
    const map = mapRef.current;
    const group = overlayLayerRef.current;
    if (!map || !group) return;

    group.clearLayers();

    // 1. Indian Ocean Maritime Shipping Lane
    if (showLanes) {
      L.polyline(SHIPPING_LANE_COORDS, {
        color: "#38bdf8",
        weight: 2,
        opacity: 0.65,
        dashArray: "6 6",
      })
        .bindTooltip("Indian Ocean East–West Maritime Lane (Suez ↔ Colombo/Hambantota ↔ Malacca)", {
          sticky: true,
        })
        .addTo(group);
    }

    // 2. Domestic economic transmission network from Colombo CBD
    if (showLinks) {
      const cmb = CORRIDORS[0];
      CORRIDORS.slice(1).forEach((hub) => {
        const tx = toneFor(hub);
        L.polyline(
          [
            [cmb.lat, cmb.lng],
            [hub.lat, hub.lng],
          ],
          {
            color: tx.hex,
            weight: hub.id === selectedId ? 2 : 1.1,
            opacity: hub.id === selectedId ? 0.75 : 0.35,
            dashArray: "3 5",
          }
        ).addTo(group);
      });
    }

    // 3. Interactive Corridor Hub Markers
    CORRIDORS.forEach((hub) => {
      const tx = toneFor(hub);
      const isActive = hub.id === selectedId;

      // Outer stress/tailwind pulse halo
      L.circleMarker([hub.lat, hub.lng], {
        radius: isActive ? 17 : 11,
        color: tx.hex,
        weight: isActive ? 2 : 1,
        fillColor: tx.hex,
        fillOpacity: isActive ? 0.25 : 0.14,
      })
        .on("click", () => setSelectedId(hub.id))
        .addTo(group);

      // Solid inner beacon
      const marker = L.circleMarker([hub.lat, hub.lng], {
        radius: isActive ? 7 : 5.5,
        color: isActive ? "#ffffff" : tx.hex,
        weight: isActive ? 2 : 1,
        fillColor: tx.hex,
        fillOpacity: 0.95,
      })
        .bindTooltip(
          `<div style="font-family:monospace;font-size:11px"><strong>${hub.code} · ${hub.name}</strong><br/><span style="color:${tx.hex}">${tx.label}${tx.impact !== null ? ` ${tx.impact >= 0 ? "+" : ""}${tx.impact.toFixed(2)}%` : ""}</span><br/><span style="opacity:.75">${tx.basis}</span></div>`,
          { direction: "top", offset: [0, -8] }
        )
        .on("click", () => setSelectedId(hub.id))
        .addTo(group);

      if (isActive) {
        marker.bringToFront();
      }
    });
  }, [toneFor, selectedId, showLanes, showLinks, isDark]);

  const handleFocusHub = (hub: CorridorHub) => {
    setSelectedId(hub.id);
    mapRef.current?.flyTo([hub.lat, hub.lng], 8, { duration: 0.45 });
  };

  const handleResetView = () => {
    mapRef.current?.flyTo(SRI_LANKA_CENTER, SRI_LANKA_ZOOM, { duration: 0.45 });
  };

  const activeTone = toneFor(activeHub);

  return (
    <div className="grid grid-cols-1 gap-2 border border-border bg-card p-2.5 xl:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
      {/* LEFT: Real Interactive Leaflet Sri Lanka Map */}
      <div className="relative flex flex-col overflow-hidden border border-border bg-background">
        {/* Map toolbar */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/40 px-2.5 py-1.5 font-mono text-[10px]">
          <div className="flex items-center gap-1.5">
            <Compass className="h-3.5 w-3.5 text-amber-500" />
            <span className="font-semibold uppercase tracking-wider text-foreground">
              Sri Lanka Live Geo-Economic Map (Leaflet)
            </span>
            <span className="hidden text-muted-foreground sm:inline">
              · {CORRIDORS.length} Strategic Hubs
            </span>
          </div>
          <div className="flex items-center gap-1">
            <button
              type="button"
              onClick={() => setShowLanes((v) => !v)}
              className={`inline-flex items-center gap-1 border px-1.5 py-0.5 text-[9.5px] cursor-pointer ${
                showLanes
                  ? "border-sky-500/50 bg-sky-500/15 text-sky-500"
                  : "border-border text-muted-foreground"
              }`}
            >
              <Anchor className="h-2.5 w-2.5" /> Shipping Lane
            </button>
            <button
              type="button"
              onClick={() => setShowLinks((v) => !v)}
              className={`inline-flex items-center gap-1 border px-1.5 py-0.5 text-[9.5px] cursor-pointer ${
                showLinks
                  ? "border-amber-500/50 bg-amber-500/15 text-amber-500"
                  : "border-border text-muted-foreground"
              }`}
            >
              <Layers className="h-2.5 w-2.5" /> Transmission
            </button>
            <button
              type="button"
              onClick={handleResetView}
              title="Reset zoom to full Sri Lanka view"
              className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 text-[9.5px] text-muted-foreground hover:text-foreground cursor-pointer"
            >
              <RotateCcw className="h-2.5 w-2.5" /> Reset
            </button>
          </div>
        </div>

        {/* Minimum height prevents layout shift; it grows with the hub panel */}
        <div className="relative min-h-[375px] w-full flex-1">
          <div ref={mapElRef} className="z-0 h-full w-full" />

          {/* Crisp overlay legend */}
          <div className="pointer-events-none absolute bottom-2 left-2 z-[400] flex items-center gap-3 border border-border/80 bg-card/90 px-2.5 py-1 font-mono text-[9.5px] backdrop-blur-xs">
            <span className="inline-flex items-center gap-1 text-emerald-500">
              <span className="h-2 w-2 rounded-full bg-emerald-500" /> Tailwind
            </span>
            <span className="inline-flex items-center gap-1 text-amber-500">
              <span className="h-2 w-2 rounded-full bg-amber-500" /> Exposed
            </span>
            <span className="inline-flex items-center gap-1 text-rose-500">
              <span className="h-2 w-2 rounded-full bg-rose-500" /> Stress
            </span>
            <span className="inline-flex items-center gap-1 text-slate-400">
              <span className="h-2 w-2 rounded-full bg-slate-400" /> Not measured
            </span>
            <span className="inline-flex items-center gap-1 text-sky-400">
              <span className="h-[2px] w-3 bg-sky-400" /> Maritime Lane
            </span>
          </div>
        </div>
      </div>

      {/* RIGHT: Dense Corridor Telemetry & Live Exposed CSE Equities (Zero Dead Space) */}
      <div className="flex flex-col justify-between gap-2.5 border border-border bg-background/70 p-3">
        <div className="space-y-2.5">
          {/* Selected Hub Header */}
          <div className="flex items-start justify-between gap-2 border-b border-border pb-2">
            <div>
              <div className="flex items-center gap-1.5 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
                <Radio className="h-3 w-3 text-amber-500" />
                <span>
                  {activeHub.code} · {activeHub.province} · {activeHub.category}
                </span>
              </div>
              <h3 className="mt-0.5 text-sm font-bold text-foreground">{activeHub.name}</h3>
            </div>
            <span
              className="shrink-0 border px-2 py-0.5 font-mono text-[10px] font-bold"
              style={{
                borderColor: activeTone.hex,
                color: activeTone.hex,
                backgroundColor: activeTone.bg,
              }}
            >
              {activeTone.label}
              {activeTone.impact !== null && ` ${activeTone.impact >= 0 ? "+" : ""}${activeTone.impact.toFixed(2)}%`}
            </span>
          </div>
          <div className="-mt-1.5 font-mono text-[9.5px] text-muted-foreground">
            {activeScenario?.title || scenarioQuery.data?.preset?.title ? `${activeScenario?.title || scenarioQuery.data?.preset?.title}: ` : ""}
            {activeTone.basis}
          </div>

          {/* Strategic Role & Transmission Matrix */}
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <div className="border border-border bg-card p-2">
              <div className="font-mono text-[9px] uppercase tracking-wider text-muted-foreground">
                Strategic Physical Asset · editorial
              </div>
              <p className="mt-1 text-[11.5px] leading-snug text-foreground/90">{activeHub.role}</p>
            </div>
            <div className="border border-border bg-card p-2">
              <div className="font-mono text-[9px] uppercase tracking-wider text-amber-500">
                Market Transmission Channel · editorial
              </div>
              <p className="mt-1 text-[11.5px] leading-snug text-foreground/90">
                {activeHub.transmissionChannel}
              </p>
            </div>
          </div>

          <div className="flex items-center justify-between border border-border bg-muted/30 px-2.5 py-1.5 font-mono text-[10px]">
            <span className="text-muted-foreground">FX / MACRO SENSITIVITY</span>
            <span className="font-semibold text-foreground">{activeHub.fxSensitivity}</span>
          </div>

          {/* Interactive 8-Hub Selector Grid */}
          <div>
            <div className="mb-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
              Jump to Sri Lanka Corridor Hub
            </div>
            <div className="grid grid-cols-2 gap-1 sm:grid-cols-4">
              {CORRIDORS.map((hub) => {
                const tx = toneFor(hub);
                const selected = hub.id === activeHub.id;
                return (
                  <button
                    key={hub.id}
                    type="button"
                    onClick={() => handleFocusHub(hub)}
                    className={`flex items-center justify-between border px-2 py-1 font-mono text-[10px] transition-colors cursor-pointer ${
                      selected
                        ? "border-amber-500/70 bg-amber-500/15 font-bold text-foreground"
                        : "border-border bg-card text-muted-foreground hover:text-foreground"
                    }`}
                  >
                    <span className="flex items-center gap-1.5 truncate">
                      <span
                        className="h-1.5 w-1.5 shrink-0 rounded-full"
                        style={{ backgroundColor: tx.hex }}
                      />
                      <span className="truncate">{hub.code}</span>
                    </span>
                    <span className="text-[8.5px] opacity-75" title="Companies with a registered office here (CSE profiles)">
                      {officeTickers.get(hub.id)?.length ?? 0}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>

        {/* Linked CSE equities: registered office (data) and operations (editorial) */}
        <div className="space-y-2 border-t border-border pt-2">
          {(
            [
              {
                key: "office",
                title: `Registered office in this hub (${officeTickers.get(activeHub.id)?.length ?? 0})`,
                note: locationsQuery.data
                  ? `CSE company profiles · ${locationsQuery.data.located} of ${locationsQuery.data.listed} listed companies located`
                  : "CSE company profiles",
                syms: (officeTickers.get(activeHub.id) ?? []).slice(0, 8),
                empty: locationsQuery.data && locationsQuery.data.located === 0
                  ? "No registered offices stored yet (run the offices backfill)."
                  : "No listed company has its registered office in this hub's districts.",
              },
              {
                key: "ops",
                title: `Operations exposure (${activeHub.tickers.length})`,
                note: "editorial mapping, not sourced",
                syms: activeHub.tickers,
                empty: "",
              },
            ] as const
          ).map((sec) => (
            <div key={sec.key}>
              <div className="mb-1 flex items-center justify-between font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
                <span>{sec.title}</span>
                <span className="normal-case tracking-normal">{sec.note}</span>
              </div>
              {sec.syms.length === 0 ? (
                <div className="border border-dashed border-border px-2 py-1.5 text-[10.5px] text-muted-foreground">{sec.empty}</div>
              ) : (
                <div className="grid grid-cols-1 gap-1 sm:grid-cols-2">
                  {sec.syms.map((sym) => {
                    const q = stockMap.get(sym.toUpperCase());
                    const imp = impactBySymbol.get(sym.toUpperCase());
                    return (
                      <TickerLink
                        key={sym}
                        symbol={sym}
                        onNavigate={onInspectStock}
                        className="flex items-center justify-between border border-border bg-card px-2 py-1.5 hover:border-amber-500/60 hover:no-underline"
                      >
                        <div className="min-w-0 pr-2">
                          <div className="font-mono text-[11px] font-bold text-amber-600 dark:text-amber-400">{sym.split(".")[0]}</div>
                          <div className="truncate text-[10px] text-muted-foreground">{q?.name || sym}</div>
                        </div>
                        <div className="shrink-0 text-right font-mono tabular">
                          <div className="text-[11px] font-semibold text-foreground">
                            {q ? formatPrice(q.price) : "—"}{" "}
                            <span className={`text-[10px] ${(q?.pct ?? 0) >= 0 ? "text-emerald-500" : "text-rose-500"}`}>{q ? formatPct(q.pct) : ""}</span>
                          </div>
                          <div
                            className={`text-[9.5px] ${typeof imp?.impact === "number" ? (imp.impact >= 0 ? "text-emerald-500" : "text-rose-500") : "text-muted-foreground"}`}
                            title={imp?.sectorLevel ? "Modelled via the sector fallback" : imp?.lowConfidence ? "Modelled, low confidence" : "Modelled impact under the active scenario"}
                          >
                            {typeof imp?.impact === "number"
                              ? `model ${imp.impact >= 0 ? "+" : ""}${imp.impact.toFixed(2)}%${imp.sectorLevel || imp.lowConfidence ? "*" : ""}`
                              : "model n/a"}
                          </div>
                        </div>
                      </TickerLink>
                    );
                  })}
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
