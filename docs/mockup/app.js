(() => {
  const DATA = window.CSE_SNAPSHOT;
  if (!DATA) {
    document.body.innerHTML = "<p style='padding:24px;color:#f43f5e'>Missing data.js snapshot.</p>";
    return;
  }

  const state = {
    heroMode: "STOCK", // "STOCK" | "ASPI"
    selectedSymbol: "JKH.N0000",
    period: "1D",
    screenerFilter: "all",
    searchQuery: "",
    sortKey: "turnover",
    sortDir: "desc",
    sectorSort: "pct",
    wireTab: "announcements",
    watchlist: new Set(["JKH.N0000", "COMB.N0000", "HNB.N0000", "SAMP.N0000", "LOLC.N0000", "AEL.N0000"]),
    compact: false,
    ctxFormat: "md",
  };

  // Formatting helpers
  const fmtNum = (n, dec = 2) => {
    if (n === null || n === undefined || Number.isNaN(Number(n))) return "—";
    return Number(n).toLocaleString("en-US", { minimumFractionDigits: dec, maximumFractionDigits: dec });
  };

  const fmtCompact = (n) => {
    if (n === null || n === undefined || Number.isNaN(Number(n))) return "—";
    const abs = Math.abs(n);
    if (abs >= 1e12) return (n / 1e12).toFixed(2) + "T";
    if (abs >= 1e9) return (n / 1e9).toFixed(2) + "B";
    if (abs >= 1e6) return (n / 1e6).toFixed(2) + "M";
    if (abs >= 1e3) return (n / 1e3).toFixed(1) + "K";
    return Math.round(n).toLocaleString("en-US");
  };

  const fmtSign = (n, dec = 2) => {
    if (n === null || n === undefined) return "—";
    const v = Number(n);
    return `${v > 0 ? "+" : ""}${fmtNum(v, dec)}`;
  };

  const signClass = (n) => (Number(n) > 0 ? "pos" : Number(n) < 0 ? "neg" : "neu");

  const shortSym = (sym) => (sym || "").replace(/\.N0000$/, "");

  const fmtTime = (ms, period) => {
    if (!ms) return "";
    const d = new Date(ms);
    if (period === "1D") {
      return d.toLocaleTimeString("en-US", { timeZone: "Asia/Colombo", hour: "2-digit", minute: "2-digit", hour12: false }) + " IST";
    }
    return d.toLocaleDateString("en-US", { timeZone: "Asia/Colombo", month: "short", day: "numeric", year: period === "1Y" ? "2-digit" : undefined });
  };

  const showToast = (msg) => {
    const el = document.getElementById("toast");
    el.textContent = msg;
    el.classList.add("show");
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => el.classList.remove("show"), 2200);
  };

  const getStock = (sym) => DATA.stocks.find((s) => s.symbol === sym) || DATA.stocks[0];

  // 1. Header & Macro Strip
  function renderHeader() {
    const isOpen = (DATA.marketStatus || "").toLowerCase().includes("open");
    const pill = document.getElementById("marketStatusPill");
    pill.classList.toggle("open", isOpen);
    document.getElementById("marketStatusText").textContent = `${DATA.marketStatus.toUpperCase()} · 04 DEC`;

    const b = DATA.breadth;
    const advW = ((b.advancers / b.total) * 100).toFixed(1);
    const decW = ((b.decliners / b.total) * 100).toFixed(1);

    const macroEl = document.getElementById("macroStrip");
    macroEl.innerHTML = `
      <div class="macro-item" data-action="aspi" title="Click to inspect ASPI intraday curve">
        <span class="macro-label">ASPI</span>
        <span class="macro-val">${fmtNum(DATA.aspi.value)}</span>
        <span class="macro-delta ${signClass(DATA.aspi.change)}">${fmtSign(DATA.aspi.change)} (${fmtSign(DATA.aspi.pct)}%)</span>
      </div>
      <div class="macro-item" data-action="aspi">
        <span class="macro-label">S&amp;P SL20</span>
        <span class="macro-val">${fmtNum(DATA.snp.value)}</span>
        <span class="macro-delta ${signClass(DATA.snp.change)}">${fmtSign(DATA.snp.change)} (${fmtSign(DATA.snp.pct)}%)</span>
      </div>
      <div class="macro-item">
        <span class="macro-label">Turnover</span>
        <span class="macro-val">LKR ${fmtCompact(DATA.marketSummary.turnover)}</span>
        <span class="macro-delta neu">${fmtCompact(DATA.marketSummary.trades)} trades</span>
      </div>
      <div class="macro-item">
        <span class="macro-label">Breadth (${b.total})</span>
        <span class="breadth-mini">
          <span class="mono pos" style="font-size:11px;">${b.advancers}▲</span>
          <span class="breadth-bar">
            <span style="width:${advW}%;background:var(--emerald);"></span>
            <span style="width:${decW}%;background:var(--rose);"></span>
          </span>
          <span class="mono neg" style="font-size:11px;">${b.decliners}▼</span>
        </span>
      </div>
      <div class="macro-item">
        <span class="macro-label">USD/LKR</span>
        <span class="macro-val">${fmtNum(DATA.fxUsd.rate, 2)}</span>
        <span class="macro-delta sky">${DATA.fxUsd.source}</span>
      </div>
    `;

    macroEl.querySelectorAll('[data-action="aspi"]').forEach((el) => {
      el.addEventListener("click", () => {
        state.heroMode = "ASPI";
        state.period = "1D";
        renderHero();
      });
    });
  }

  // 2. Hero Security / ASPI Chart Panel
  function renderHero() {
    document.querySelectorAll("#heroSwitchTabs .tab-btn").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.hero === state.heroMode);
    });

    if (state.heroMode === "ASPI") {
      document.getElementById("heroModeTag").textContent = "INDEX · GP";
      document.getElementById("heroPanelTitle").textContent = "All Share Price Index";
      document.getElementById("heroSubMeta").textContent = "Colombo Stock Exchange Benchmark";
      document.getElementById("heroSymbol").textContent = "ASPI";
      document.getElementById("heroIsin").textContent = "BENCHMARK";
      document.getElementById("heroBadge").textContent = `${DATA.breadth.total} Traded`;
      document.getElementById("heroName").textContent = "ALL SHARE PRICE INDEX — COLOMBO STOCK EXCHANGE";
      document.getElementById("heroCurrency").textContent = "PTS ";
      document.getElementById("heroPrice").textContent = fmtNum(DATA.aspi.value);

      const chgEl = document.getElementById("heroChange");
      chgEl.className = `hero-change ${signClass(DATA.aspi.change)}`;
      chgEl.textContent = `${fmtSign(DATA.aspi.change)} (${fmtSign(DATA.aspi.pct)}%) today`;

      document.querySelectorAll("#periodTabs .tab-btn").forEach((btn) => {
        btn.disabled = btn.dataset.period !== "1D";
        btn.style.opacity = btn.disabled ? "0.35" : "1";
        btn.classList.toggle("active", btn.dataset.period === "1D");
      });

      document.getElementById("chartCaption").textContent = `Real CSE intraday ASPI curve (${DATA.aspiChart.length} sampled minute ticks)`;
      renderSvgChart(DATA.aspiChart, DATA.aspi.value - DATA.aspi.change, "1D", "pts");

      const dayPos = rangePct(DATA.aspi.value, DATA.aspi.low, DATA.aspi.high);
      document.getElementById("statsStrip").innerHTML = `
        <div class="stat-cell">
          <div class="stat-label">Session High</div>
          <div class="stat-value">${fmtNum(DATA.aspi.high)}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">Session Low</div>
          <div class="stat-value">${fmtNum(DATA.aspi.low)}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">Day Range</div>
          <div class="stat-value">${fmtNum(DATA.aspi.low, 0)} – ${fmtNum(DATA.aspi.high, 0)}</div>
          <div class="range-track"><div class="range-marker" style="left:${dayPos}%"></div></div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">S&amp;P SL20</div>
          <div class="stat-value">${fmtNum(DATA.snp.value)}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">Market Turnover</div>
          <div class="stat-value">LKR ${fmtCompact(DATA.marketSummary.turnover)}</div>
        </div>
        <div class="stat-cell">
          <div class="stat-label">Share Volume</div>
          <div class="stat-value">${fmtCompact(DATA.marketSummary.shareVolume)}</div>
        </div>
      `;
      return;
    }

    const stock = getStock(state.selectedSymbol);
    const detail = DATA.companyDetails[stock.symbol];
    const charts = DATA.stockCharts[stock.symbol];

    document.getElementById("heroModeTag").textContent = "EQUITY · GP";
    document.getElementById("heroPanelTitle").textContent = "Security Tearsheet & Price Action";
    document.getElementById("heroSubMeta").textContent = charts ? "Live 1D–1Y CSE tick & bar series" : "Session quote snapshot";
    document.getElementById("heroSymbol").textContent = stock.symbol;
    document.getElementById("heroIsin").textContent = detail?.isin ? `ISIN ${detail.isin}` : `ID #${stock.id}`;

    const badge = document.getElementById("heroBadge");
    badge.className = `badge ${signClass(stock.change)}`;
    badge.textContent = stock.change > 0 ? "Advancing" : stock.change < 0 ? "Declining" : "Unchanged";

    document.getElementById("heroName").textContent = stock.name;
    document.getElementById("heroCurrency").textContent = "LKR ";
    document.getElementById("heroPrice").textContent = fmtNum(stock.price);

    const chgEl = document.getElementById("heroChange");
    chgEl.className = `hero-change ${signClass(stock.change)}`;
    chgEl.textContent = `${fmtSign(stock.change)} (${fmtSign(stock.pct)}%) vs prev close ${fmtNum(stock.prevClose)}`;

    document.querySelectorAll("#periodTabs .tab-btn").forEach((btn) => {
      const hasData = charts && charts[btn.dataset.period] && charts[btn.dataset.period].length > 1;
      btn.disabled = !hasData;
      btn.style.opacity = hasData ? "1" : "0.35";
      btn.classList.toggle("active", btn.dataset.period === state.period && hasData);
    });

    let points = charts?.[state.period];
    if (!points || points.length < 2) {
      // Fallback 4-point session path from real OHLC when multi-timeframe series wasn't preloaded in static mockup
      const baseT = stock.lastTradedTime || Date.now();
      points = [
        { t: baseT - 18000000, p: stock.prevClose || stock.open || stock.price, q: 0 },
        { t: baseT - 12000000, p: stock.open || stock.price, q: Math.round((stock.volume || 0) * 0.25) },
        { t: baseT - 6000000, p: stock.high || stock.price, q: Math.round((stock.volume || 0) * 0.35) },
        { t: baseT - 2000000, p: stock.low || stock.price, q: Math.round((stock.volume || 0) * 0.2) },
        { t: baseT, p: stock.price, q: Math.round((stock.volume || 0) * 0.2) },
      ];
      document.getElementById("chartCaption").textContent = `Session OHLC path (select a blue-dot ticker like JKH, COMB, HNB, LOLC for full 1D–1Y CSE ticks)`;
    } else {
      document.getElementById("chartCaption").textContent = `Real CSE ${state.period} series (${points.length} data points) · Hover to inspect`;
    }

    renderSvgChart(points, stock.prevClose, state.period, "LKR");

    const dayPos = rangePct(stock.price, stock.low, stock.high);
    const p12Low = detail?.p12Low;
    const p12High = detail?.p12Hi;
    const w52Pos = p12Low && p12High ? rangePct(stock.price, p12Low, p12High) : 50;

    document.getElementById("statsStrip").innerHTML = `
      <div class="stat-cell">
        <div class="stat-label">Market Cap</div>
        <div class="stat-value">LKR ${fmtCompact(stock.marketCap)}</div>
        <div class="card-sub">${detail?.marketCapPct ? fmtNum(detail.marketCapPct, 2) + "% of CSE" : "—"}</div>
      </div>
      <div class="stat-cell">
        <div class="stat-label">Day Turnover</div>
        <div class="stat-value">LKR ${fmtCompact(stock.turnover)}</div>
        <div class="card-sub">${fmtCompact(stock.trades)} trades</div>
      </div>
      <div class="stat-cell">
        <div class="stat-label">Share Volume</div>
        <div class="stat-value">${fmtCompact(stock.volume)}</div>
        <div class="card-sub">Open ${fmtNum(stock.open)}</div>
      </div>
      <div class="stat-cell">
        <div class="stat-label">Day Range</div>
        <div class="stat-value">${fmtNum(stock.low)} – ${fmtNum(stock.high)}</div>
        <div class="range-track"><div class="range-marker" style="left:${dayPos}%"></div></div>
      </div>
      <div class="stat-cell">
        <div class="stat-label">52-Week Range</div>
        <div class="stat-value">${p12Low ? `${fmtNum(p12Low)} – ${fmtNum(p12High)}` : "On-demand"}</div>
        ${p12Low ? `<div class="range-track"><div class="range-marker" style="left:${w52Pos}%"></div></div>` : ""}
      </div>
      <div class="stat-cell">
        <div class="stat-label">Beta (ASPI / SL20)</div>
        <div class="stat-value">${detail?.betaAspi ? `${fmtNum(detail.betaAspi, 2)} / ${fmtNum(detail.betaSl20, 2)}` : "On-demand"}</div>
        <div class="card-sub">Prev ${fmtNum(stock.prevClose)}</div>
      </div>
    `;
  }

  function rangePct(val, lo, hi) {
    if (!hi || hi <= lo) return 50;
    return Math.max(2, Math.min(98, ((val - lo) / (hi - lo)) * 100));
  }

  // Interactive shadcn-style SVG Area + Volume Chart
  function renderSvgChart(points, baseline, period, unit) {
    const svg = document.getElementById("chartSvg");
    const tooltip = document.getElementById("chartTooltip");
    const wrap = document.getElementById("chartWrap");
    const W = Math.max(320, Math.round((wrap?.clientWidth || 760) - 24));
    const H = 230;
    svg.setAttribute("viewBox", `0 0 ${W} ${H}`);
    const padL = 8, padR = 58, padT = 14, padB = 26;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const prices = points.map((p) => p.p);
    let minP = Math.min(...prices);
    let maxP = Math.max(...prices);
    if (baseline && period === "1D") {
      minP = Math.min(minP, baseline);
      maxP = Math.max(maxP, baseline);
    }
    const span = maxP - minP || Math.max(1, maxP * 0.02);
    minP -= span * 0.08;
    maxP += span * 0.08;

    const maxQ = Math.max(...points.map((p) => p.q || 0), 1);

    const xOf = (i) => padL + (i / Math.max(1, points.length - 1)) * plotW;
    const yOf = (p) => padT + ((maxP - p) / (maxP - minP)) * plotH;

    const firstP = period === "1D" && baseline ? baseline : points[0].p;
    const lastP = points[points.length - 1].p;
    const isPos = lastP >= firstP;
    const strokeColor = isPos ? "#10b981" : "#f43f5e";
    const fillId = isPos ? "gradPos" : "gradNeg";

    const lineD = points.map((pt, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(pt.p).toFixed(1)}`).join(" ");
    const areaD = `${lineD} L${xOf(points.length - 1).toFixed(1)},${(padT + plotH).toFixed(1)} L${xOf(0).toFixed(1)},${(padT + plotH).toFixed(1)} Z`;

    // Y-axis ticks (4 levels)
    const yTicks = [0, 0.33, 0.66, 1].map((r) => {
      const val = maxP - r * (maxP - minP);
      const y = padT + r * plotH;
      return `
        <line x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" stroke="rgba(255,255,255,0.06)" stroke-dasharray="2 3" />
        <text x="${W - padR + 6}" y="${(y + 3.5).toFixed(1)}" fill="#71717a" font-size="10" font-family="JetBrains Mono, monospace">${fmtNum(val, val >= 1000 ? 0 : 2)}</text>
      `;
    }).join("");

    // X-axis ticks (4 labels)
    const xIdx = [0, Math.floor(points.length * 0.33), Math.floor(points.length * 0.66), points.length - 1];
    const xTicks = [...new Set(xIdx)].map((idx) => {
      const x = xOf(idx);
      const anchor = idx === 0 ? "start" : idx === points.length - 1 ? "end" : "middle";
      return `<text x="${x.toFixed(1)}" y="${H - 6}" text-anchor="${anchor}" fill="#71717a" font-size="10" font-family="JetBrains Mono, monospace">${fmtTime(points[idx].t, period)}</text>`;
    }).join("");

    // Volume histogram bars
    const barW = Math.max(2, (plotW / points.length) * 0.55);
    const volBars = points.map((pt, i) => {
      if (!pt.q) return "";
      const bh = (pt.q / maxQ) * (plotH * 0.24);
      return `<rect x="${(xOf(i) - barW / 2).toFixed(1)}" y="${(padT + plotH - bh).toFixed(1)}" width="${barW.toFixed(1)}" height="${bh.toFixed(1)}" fill="rgba(161,161,170,0.18)" rx="1" />`;
    }).join("");

    // Baseline dashed line
    const baseLineSvg = baseline && period === "1D"
      ? `<line x1="${padL}" y1="${yOf(baseline).toFixed(1)}" x2="${W - padR}" y2="${yOf(baseline).toFixed(1)}" stroke="rgba(245,158,11,0.45)" stroke-dasharray="4 4" stroke-width="1" />`
      : "";

    svg.innerHTML = `
      <defs>
        <linearGradient id="gradPos" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#10b981" stop-opacity="0.28" />
          <stop offset="100%" stop-color="#10b981" stop-opacity="0.01" />
        </linearGradient>
        <linearGradient id="gradNeg" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#f43f5e" stop-opacity="0.28" />
          <stop offset="100%" stop-color="#f43f5e" stop-opacity="0.01" />
        </linearGradient>
      </defs>
      ${yTicks}
      ${volBars}
      ${baseLineSvg}
      <path d="${areaD}" fill="url(#${fillId})" />
      <path d="${lineD}" fill="none" stroke="${strokeColor}" stroke-width="1.8" stroke-linejoin="round" />
      <line id="crossV" x1="0" y1="${padT}" x2="0" y2="${padT + plotH}" stroke="rgba(255,255,255,0.28)" stroke-dasharray="2 2" style="display:none;" />
      <circle id="crossDot" cx="0" cy="0" r="4" fill="${strokeColor}" stroke="#09090b" stroke-width="2" style="display:none;" />
      ${xTicks}
      <rect id="chartHit" x="${padL}" y="${padT}" width="${plotW}" height="${plotH}" fill="transparent" style="cursor:crosshair;" />
    `;

    const hit = svg.querySelector("#chartHit");
    const crossV = svg.querySelector("#crossV");
    const crossDot = svg.querySelector("#crossDot");

    hit.addEventListener("mousemove", (e) => {
      const rect = svg.getBoundingClientRect();
      const relX = ((e.clientX - rect.left) / rect.width) * W;
      const ratio = Math.max(0, Math.min(1, (relX - padL) / plotW));
      const idx = Math.round(ratio * (points.length - 1));
      const pt = points[idx];
      const cx = xOf(idx);
      const cy = yOf(pt.p);

      crossV.setAttribute("x1", cx);
      crossV.setAttribute("x2", cx);
      crossV.style.display = "block";
      crossDot.setAttribute("cx", cx);
      crossDot.setAttribute("cy", cy);
      crossDot.style.display = "block";

      const diff = pt.p - firstP;
      const diffPct = firstP ? (diff / firstP) * 100 : 0;
      tooltip.style.display = "block";
      tooltip.innerHTML = `
        <div style="color:#a1a1aa;font-size:10px;">${fmtTime(pt.t, period)}</div>
        <div style="font-size:13px;font-weight:700;color:#f4f4f5;">${unit === "LKR" ? "LKR " : ""}${fmtNum(pt.p)} <span class="${signClass(diff)}" style="font-size:11px;">(${fmtSign(diffPct)}%)</span></div>
        ${pt.q ? `<div style="color:#a1a1aa;font-size:10px;">Vol: ${fmtCompact(pt.q)} shares</div>` : ""}
      `;
    });

    hit.addEventListener("mouseleave", () => {
      crossV.style.display = "none";
      crossDot.style.display = "none";
      tooltip.style.display = "none";
    });
  }

  // 3. Sortable Screener Table (TanStack Table preview)
  function getFilteredStocks() {
    let list = [...DATA.stocks];
    if (state.screenerFilter === "watchlist") {
      list = list.filter((s) => state.watchlist.has(s.symbol));
    } else if (state.screenerFilter === "gainers") {
      list = list.filter((s) => (s.pct || 0) > 0).sort((a, b) => (b.pct || 0) - (a.pct || 0));
    } else if (state.screenerFilter === "losers") {
      list = list.filter((s) => (s.pct || 0) < 0).sort((a, b) => (a.pct || 0) - (b.pct || 0));
    } else if (state.screenerFilter === "active") {
      list = list.sort((a, b) => (b.turnover || 0) - (a.turnover || 0));
    }

    const q = state.searchQuery.trim().toLowerCase();
    if (q) {
      list = list.filter((s) => s.symbol.toLowerCase().includes(q) || s.name.toLowerCase().includes(q));
    }

    const dir = state.sortDir === "asc" ? 1 : -1;
    list.sort((a, b) => {
      const av = a[state.sortKey];
      const bv = b[state.sortKey];
      if (typeof av === "string") return av.localeCompare(bv) * dir;
      return ((av || 0) - (bv || 0)) * dir;
    });
    return list;
  }

  function renderTable() {
    const rows = getFilteredStocks();
    document.getElementById("tableCountMeta").textContent = `${rows.length} of ${DATA.stocks.length} curated · ${DATA.breadth.total} total CSE traded`;

    const tbody = document.getElementById("marketTableBody");
    tbody.innerHTML = rows.map((s) => {
      const isSel = state.heroMode === "STOCK" && s.symbol === state.selectedSymbol;
      const isStar = state.watchlist.has(s.symbol);
      const hasCharts = Boolean(DATA.stockCharts[s.symbol]);
      return `
        <tr class="${isSel ? "selected" : ""}" data-symbol="${s.symbol}">
          <td>
            <button type="button" class="star-btn ${isStar ? "active" : ""}" data-star="${s.symbol}" title="Toggle watchlist">${isStar ? "★" : "☆"}</button>
          </td>
          <td>
            <div class="sym-cell">
              <span class="sym-code">${shortSym(s.symbol)} ${hasCharts ? '<span class="chart-avail-dot" title="1D–1Y CSE chart loaded"></span>' : ""}</span>
              <span class="sym-name">${s.name}</span>
            </div>
          </td>
          <td class="num mono" style="font-weight:600;">${fmtNum(s.price)}</td>
          <td class="num"><span class="pct-pill ${signClass(s.pct)}">${fmtSign(s.pct)}%</span></td>
          <td class="num mono neu">${fmtCompact(s.volume)}</td>
          <td class="num mono">${fmtCompact(s.turnover)}</td>
          <td class="num mono neu">${fmtCompact(s.marketCap)}</td>
        </tr>
      `;
    }).join("");

    tbody.querySelectorAll("tr").forEach((tr) => {
      tr.addEventListener("click", (e) => {
        if (e.target.closest("[data-star]")) return;
        selectStock(tr.dataset.symbol);
      });
    });

    tbody.querySelectorAll("[data-star]").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const sym = btn.dataset.star;
        if (state.watchlist.has(sym)) {
          state.watchlist.delete(sym);
          showToast(`Removed ${shortSym(sym)} from watchlist`);
        } else {
          state.watchlist.add(sym);
          showToast(`Added ${shortSym(sym)} to watchlist`);
        }
        renderTable();
      });
    });
  }

  function selectStock(symbol) {
    state.heroMode = "STOCK";
    state.selectedSymbol = symbol;
    if (!DATA.stockCharts[symbol]?.[state.period]) {
      state.period = "1D";
    }
    renderHero();
    renderTable();
  }

  // 4. Sector Heatmap
  function renderSectors() {
    const list = [...DATA.sectors];
    if (state.sectorSort === "turnover") {
      list.sort((a, b) => (b.turnover || 0) - (a.turnover || 0));
    } else {
      list.sort((a, b) => (b.pct || 0) - (a.pct || 0));
    }

    document.getElementById("sectorGrid").innerHTML = list.map((sec) => `
      <div class="sector-tile ${signClass(sec.pct)}">
        <div class="sector-top">
          <span class="sector-name" title="${sec.name}">${sec.name}</span>
          <span class="sector-pct ${signClass(sec.pct)}">${fmtSign(sec.pct)}%</span>
        </div>
        <div class="sector-meta">
          <span>${fmtNum(sec.value, 1)}</span>
          <span>LKR ${fmtCompact(sec.turnover)}</span>
        </div>
      </div>
    `).join("");
  }

  // 5. Live Wire (Filings, Financial PDFs, EconomyNext RSS)
  function renderWire() {
    const el = document.getElementById("wireList");
    if (state.wireTab === "announcements") {
      el.innerHTML = DATA.announcements.map((a) => `
        <div class="wire-item">
          <div class="wire-meta">
            <span class="wire-cat">${a.category || "DISCLOSURE"}</span>
            <span>${a.date || ""}</span>
          </div>
          <div class="wire-title">${a.company}</div>
        </div>
      `).join("");
    } else if (state.wireTab === "financials") {
      el.innerHTML = DATA.financials.map((f) => `
        <a class="wire-item" href="${f.pdfUrl || "#"}" target="_blank" rel="noopener noreferrer">
          <div class="wire-meta">
            <span class="wire-cat">${f.symbol || "FILING"} · PDF</span>
            <span>${f.date || ""}</span>
          </div>
          <div class="wire-title">${f.company}</div>
          <div class="wire-sub">${f.title} ↗</div>
        </a>
      `).join("");
    } else {
      el.innerHTML = DATA.news.map((n) => `
        <a class="wire-item" href="${n.link}" target="_blank" rel="noopener noreferrer">
          <div class="wire-meta">
            <span class="wire-cat news">ECONOMYNEXT · ${n.category}</span>
            <span>${(n.pubDate || "").slice(0, 16)}</span>
          </div>
          <div class="wire-title">${n.title} ↗</div>
        </a>
      `).join("");
    }
  }

  // 6. Agentic-First Market Intelligence (Grounded on live snapshot)
  function runAgentPrompt(kind, customQuery = "") {
    const out = document.getElementById("agentOutput");
    const chip = (sym) => `<button type="button" class="ticker-chip" data-chip="${sym}">$${shortSym(sym)}</button>`;

    const topSectors = [...DATA.sectors].sort((a, b) => (b.pct || 0) - (a.pct || 0));
    const bestSec = topSectors[0];
    const worstSec = topSectors[topSectors.length - 1];
    const topTurn = [...DATA.stocks].sort((a, b) => (b.turnover || 0) - (a.turnover || 0)).slice(0, 3);
    const banks = ["COMB.N0000", "HNB.N0000", "SAMP.N0000", "NTB.N0000", "NDB.N0000"]
      .map((sym) => DATA.stocks.find((s) => s.symbol === sym))
      .filter(Boolean);

    let html = "";

    if (kind === "selected") {
      const s = getStock(state.selectedSymbol);
      const d = DATA.companyDetails[s.symbol];
      html = `
        <div><strong class="sky">Security Brief · ${s.symbol}</strong> (${s.name})</div>
        <ul>
          <li>Last traded at <span class="mono">LKR ${fmtNum(s.price)}</span> (<span class="mono ${signClass(s.pct)}">${fmtSign(s.pct)}%</span>) on <span class="mono">LKR ${fmtCompact(s.turnover)}</span> turnover (${fmtCompact(s.volume)} shares across ${fmtCompact(s.trades)} trades).</li>
          <li>Market Cap stands at <span class="mono">LKR ${fmtCompact(s.marketCap)}</span>${d?.marketCapPct ? ` (${fmtNum(d.marketCapPct, 2)}% of total CSE market cap)` : ""}.</li>
          ${d?.p12Hi ? `<li>52-week range: <span class="mono">LKR ${fmtNum(d.p12Low)} – ${fmtNum(d.p12Hi)}</span> · Beta vs ASPI: <span class="mono">${fmtNum(d.betaAspi, 2)}</span>, vs S&amp;P SL20: <span class="mono">${fmtNum(d.betaSl20, 2)}</span>.</li>` : `<li>Day range: <span class="mono">LKR ${fmtNum(s.low)} – ${fmtNum(s.high)}</span> vs open <span class="mono">LKR ${fmtNum(s.open)}</span>.</li>`}
        </ul>
      `;
    } else if (kind === "banks") {
      html = `
        <div><strong class="sky">Banking Peer Snapshot</strong> (live CSE quotes)</div>
        <ul>
          ${banks.map((b) => `<li>${chip(b.symbol)} <span class="mono">LKR ${fmtNum(b.price)}</span> (<span class="mono ${signClass(b.pct)}">${fmtSign(b.pct)}%</span>) · Turnover <span class="mono">LKR ${fmtCompact(b.turnover)}</span> · Mkt Cap <span class="mono">LKR ${fmtCompact(b.marketCap)}</span></li>`).join("")}
        </ul>
      `;
    } else if (kind === "sectors") {
      html = `
        <div><strong class="sky">Sector Rotation</strong> (${DATA.sectors.length} GICS Industry Groups)</div>
        <ul>
          <li><strong>Leaders:</strong> ${topSectors.slice(0, 3).map((s) => `${s.name} (<span class="mono ${signClass(s.pct)}">${fmtSign(s.pct)}%</span>)`).join(", ")}.</li>
          <li><strong>Laggards:</strong> ${topSectors.slice(-3).reverse().map((s) => `${s.name} (<span class="mono ${signClass(s.pct)}">${fmtSign(s.pct)}%</span>)`).join(", ")}.</li>
          <li><strong>Heaviest Turnover:</strong> ${[...DATA.sectors].sort((a, b) => (b.turnover || 0) - (a.turnover || 0)).slice(0, 2).map((s) => `${s.name} (<span class="mono">LKR ${fmtCompact(s.turnover)}</span>)`).join(" & ")}.</li>
        </ul>
      `;
    } else if (kind === "filings") {
      html = `
        <div><strong class="sky">Disclosures &amp; Wire Scan</strong></div>
        <ul>
          <li><strong>Latest CSE Filings:</strong> ${DATA.announcements.slice(0, 3).map((a) => `${a.company} (${a.category})`).join("; ")}.</li>
          <li><strong>Cross-source Signal:</strong> EconomyNext reports <em>"${DATA.news[0]?.title}"</em> alongside Lankem Developments' related-party disclosure on CSE.</li>
          <li><strong>Financial PDFs:</strong> ${DATA.financials[0]?.company} uploaded <em>${DATA.financials[0]?.title}</em>.</li>
        </ul>
      `;
    } else if (kind === "custom") {
      const q = customQuery.toLowerCase();
      const matchedStock = DATA.stocks.find((s) => q.includes(shortSym(s.symbol).toLowerCase()) || q.includes(s.symbol.toLowerCase()));
      if (matchedStock) {
        selectStock(matchedStock.symbol);
        return runAgentPrompt("selected");
      }
      if (q.includes("bank")) return runAgentPrompt("banks");
      if (q.includes("sector")) return runAgentPrompt("sectors");
      if (q.includes("filing") || q.includes("news") || q.includes("annc") || q.includes("disclosure")) return runAgentPrompt("filings");
      return runAgentPrompt("brief");
    } else {
      // Default Executive Session Brief
      html = `
        <div><strong class="sky">Session Brief · Colombo Stock Exchange</strong></div>
        <ul>
          <li><strong>ASPI</strong> closed at <span class="mono">${fmtNum(DATA.aspi.value)}</span> (<span class="mono ${signClass(DATA.aspi.pct)}">${fmtSign(DATA.aspi.pct)}%</span>) while <strong>S&amp;P SL20</strong> edged to <span class="mono">${fmtNum(DATA.snp.value)}</span> (<span class="mono ${signClass(DATA.snp.pct)}">${fmtSign(DATA.snp.pct)}%</span>) on <span class="mono">LKR ${fmtCompact(DATA.marketSummary.turnover)}</span> turnover.</li>
          <li><strong>Breadth balanced:</strong> <span class="mono pos">${DATA.breadth.advancers}</span> advancers vs <span class="mono neg">${DATA.breadth.decliners}</span> decliners. <strong>${bestSec.name}</strong> led (<span class="mono pos">${fmtSign(bestSec.pct)}%</span>); <strong>${worstSec.name}</strong> lagged (<span class="mono neg">${fmtSign(worstSec.pct)}%</span>).</li>
          <li><strong>Turnover leaders:</strong> ${topTurn.map((s) => `${chip(s.symbol)} <span class="mono ${signClass(s.pct)}">${fmtSign(s.pct)}%</span>`).join(" · ")} · <strong>CBSL USD/LKR:</strong> <span class="mono">${fmtNum(DATA.fxUsd.rate, 2)}</span>.</li>
        </ul>
      `;
    }

    out.innerHTML = html;
    out.querySelectorAll("[data-chip]").forEach((btn) => {
      btn.addEventListener("click", () => selectStock(btn.dataset.chip));
    });
  }

  // 7. Structured LLM Context Generator (/api/v1/context preview)
  function buildLlmContext(format) {
    const sel = getStock(state.selectedSymbol);
    const det = DATA.companyDetails[sel.symbol];
    const payload = {
      exchange: "CSE (XCOL)",
      capturedAt: DATA.capturedAt,
      marketStatus: DATA.marketStatus,
      indices: { aspi: DATA.aspi, spSl20: DATA.snp },
      turnoverLkr: DATA.marketSummary.turnover,
      breadth: DATA.breadth,
      fxUsdLkr: DATA.fxUsd,
      focusedSecurity: { ...sel, betaAspi: det?.betaAspi, p12Range: det ? [det.p12Low, det.p12Hi] : null },
      topSectors: [...DATA.sectors].sort((a, b) => (b.pct || 0) - (a.pct || 0)).slice(0, 5),
      latestAnnouncements: DATA.announcements.slice(0, 5),
    };

    if (format === "json") {
      return JSON.stringify(payload, null, 2);
    }

    return [
      `# CSE Market Context (${DATA.capturedAt})`,
      `- **Status:** ${DATA.marketStatus}`,
      `- **ASPI:** ${fmtNum(DATA.aspi.value)} (${fmtSign(DATA.aspi.pct)}%) | **S&P SL20:** ${fmtNum(DATA.snp.value)} (${fmtSign(DATA.snp.pct)}%)`,
      `- **Turnover:** LKR ${fmtCompact(DATA.marketSummary.turnover)} | **Trades:** ${DATA.marketSummary.trades} | **Breadth:** ${DATA.breadth.advancers}↑ / ${DATA.breadth.decliners}↓ / ${DATA.breadth.unchanged}—`,
      `- **CBSL USD/LKR:** ${fmtNum(DATA.fxUsd.rate, 2)} (${DATA.fxUsd.date})`,
      ``,
      `## Focused Security: ${sel.symbol} (${sel.name})`,
      `- Price: LKR ${fmtNum(sel.price)} (${fmtSign(sel.pct)}%) | Day Range: ${fmtNum(sel.low)}–${fmtNum(sel.high)}`,
      `- Turnover: LKR ${fmtCompact(sel.turnover)} | Volume: ${fmtCompact(sel.volume)} | Market Cap: LKR ${fmtCompact(sel.marketCap)}`,
      det?.p12Hi ? `- 52W Range: ${fmtNum(det.p12Low)}–${fmtNum(det.p12Hi)} | Beta (ASPI/SL20): ${fmtNum(det.betaAspi, 2)} / ${fmtNum(det.betaSl20, 2)}` : "",
      ``,
      `## Top Filings`,
      ...DATA.announcements.slice(0, 4).map((a) => `- [${a.date}] **${a.company}** — ${a.category}`),
    ].filter(Boolean).join("\n");
  }

  // 8. Command Palette
  const cmdModal = document.getElementById("cmdModal");
  const cmdInput = document.getElementById("cmdInput");
  const cmdList = document.getElementById("cmdList");

  const COMMANDS = [
    { type: "VERB", code: "ASPI", label: "Load All Share Price Index intraday chart", run: () => { state.heroMode = "ASPI"; renderHero(); } },
    { type: "VERB", code: "MOST", label: "Filter screener by top session turnover", run: () => setScreenerTab("active") },
    { type: "VERB", code: "GAIN", label: "Filter screener by top gainers", run: () => setScreenerTab("gainers") },
    { type: "VERB", code: "LOSE", label: "Filter screener by top losers", run: () => setScreenerTab("losers") },
    { type: "VERB", code: "ANNC", label: "Switch Live Wire to CSE corporate filings", run: () => setWireTab("announcements") },
    { type: "VERB", code: "NEWS", label: "Switch Live Wire to EconomyNext RSS", run: () => setWireTab("news") },
    { type: "VERB", code: "CTX", label: "Open LLM-ready JSON / Markdown context export", run: () => openContextModal() },
  ];

  function openCmd() {
    cmdModal.classList.add("open");
    cmdInput.value = "";
    renderCmdList("");
    setTimeout(() => cmdInput.focus(), 20);
  }

  function closeCmd() {
    cmdModal.classList.remove("open");
  }

  function renderCmdList(query) {
    const q = query.trim().toLowerCase();
    const matchedStocks = DATA.stocks
      .filter((s) => !q || s.symbol.toLowerCase().includes(q) || s.name.toLowerCase().includes(q))
      .slice(0, 6);
    const matchedCmds = COMMANDS.filter((c) => !q || c.code.toLowerCase().includes(q) || c.label.toLowerCase().includes(q));

    let html = "";
    if (q.length > 2) {
      html += `
        <div class="cmd-group-label">Agentic Query</div>
        <div class="cmd-row" data-cmd-agent="1">
          <div class="cmd-row-left">
            <span class="card-tag sky">ASK</span>
            <span>Ask Terminal Intelligence: <strong>"${query}"</strong></span>
          </div>
          <kbd>↵</kbd>
        </div>
      `;
    }

    if (matchedStocks.length) {
      html += `<div class="cmd-group-label">Securities (CSE)</div>`;
      html += matchedStocks.map((s) => `
        <div class="cmd-row" data-cmd-sym="${s.symbol}">
          <div class="cmd-row-left">
            <span class="mono" style="font-weight:700;color:var(--amber);min-width:74px;">${shortSym(s.symbol)}</span>
            <span style="color:var(--text-secondary);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${s.name}</span>
          </div>
          <span class="mono ${signClass(s.pct)}">${fmtNum(s.price)} (${fmtSign(s.pct)}%)</span>
        </div>
      `).join("");
    }

    if (matchedCmds.length) {
      html += `<div class="cmd-group-label">Terminal Functions</div>`;
      html += matchedCmds.map((c, idx) => `
        <div class="cmd-row" data-cmd-verb="${c.code}">
          <div class="cmd-row-left">
            <span class="card-tag">${c.code}</span>
            <span>${c.label}</span>
          </div>
          <kbd>GO</kbd>
        </div>
      `).join("");
    }

    cmdList.innerHTML = html;

    cmdList.querySelectorAll("[data-cmd-sym]").forEach((row) => {
      row.addEventListener("click", () => {
        selectStock(row.dataset.cmdSym);
        closeCmd();
      });
    });
    cmdList.querySelectorAll("[data-cmd-verb]").forEach((row) => {
      row.addEventListener("click", () => {
        const cmd = COMMANDS.find((c) => c.code === row.dataset.cmdVerb);
        if (cmd) cmd.run();
        closeCmd();
      });
    });
    const askRow = cmdList.querySelector("[data-cmd-agent]");
    if (askRow) {
      askRow.addEventListener("click", () => {
        runAgentPrompt("custom", cmdInput.value);
        closeCmd();
      });
    }
  }

  function setScreenerTab(filter) {
    state.screenerFilter = filter;
    document.querySelectorAll("#screenerTabs .tab-btn").forEach((b) => b.classList.toggle("active", b.dataset.filter === filter));
    renderTable();
  }

  function setWireTab(tab) {
    state.wireTab = tab;
    document.querySelectorAll("#wireTabs .tab-btn").forEach((b) => b.classList.toggle("active", b.dataset.wire === tab));
    renderWire();
  }

  // Context Modal
  const contextModal = document.getElementById("contextModal");
  function openContextModal() {
    document.getElementById("contextPre").textContent = buildLlmContext(state.ctxFormat);
    contextModal.classList.add("open");
  }

  // Event wiring
  document.getElementById("commandTrigger").addEventListener("click", openCmd);
  cmdModal.addEventListener("click", (e) => { if (e.target === cmdModal) closeCmd(); });
  cmdInput.addEventListener("input", () => renderCmdList(cmdInput.value));
  cmdInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      const first = cmdList.querySelector(".cmd-row");
      if (first) first.click();
    }
  });

  document.getElementById("contextBtn").addEventListener("click", openContextModal);
  document.getElementById("closeCtxBtn").addEventListener("click", () => contextModal.classList.remove("open"));
  contextModal.addEventListener("click", (e) => { if (e.target === contextModal) contextModal.classList.remove("open"); });
  document.querySelectorAll("#ctxFormatTabs .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.ctxFormat = btn.dataset.ctx;
      document.querySelectorAll("#ctxFormatTabs .tab-btn").forEach((b) => b.classList.toggle("active", b === btn));
      document.getElementById("contextPre").textContent = buildLlmContext(state.ctxFormat);
    });
  });
  document.getElementById("copyCtxBtn").addEventListener("click", () => {
    navigator.clipboard?.writeText(buildLlmContext(state.ctxFormat));
    showToast(`Copied ${state.ctxFormat.toUpperCase()} market context`);
  });

  document.getElementById("densityBtn").addEventListener("click", (e) => {
    state.compact = !state.compact;
    document.body.classList.toggle("compact", state.compact);
    e.currentTarget.textContent = `Compact: ${state.compact ? "On" : "Off"}`;
  });

  document.querySelectorAll("#heroSwitchTabs .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.heroMode = btn.dataset.hero;
      renderHero();
      renderTable();
    });
  });

  document.querySelectorAll("#periodTabs .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (btn.disabled) return;
      state.period = btn.dataset.period;
      renderHero();
    });
  });

  document.querySelectorAll("#screenerTabs .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => setScreenerTab(btn.dataset.filter));
  });

  document.getElementById("tableSearch").addEventListener("input", (e) => {
    state.searchQuery = e.target.value;
    renderTable();
  });

  document.querySelectorAll("table.market-table th[data-sort]").forEach((th) => {
    th.addEventListener("click", () => {
      const key = th.dataset.sort;
      if (state.sortKey === key) {
        state.sortDir = state.sortDir === "desc" ? "asc" : "desc";
      } else {
        state.sortKey = key;
        state.sortDir = key === "symbol" ? "asc" : "desc";
      }
      renderTable();
    });
  });

  document.querySelectorAll("#sectorSortTabs .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.sectorSort = btn.dataset.secSort;
      document.querySelectorAll("#sectorSortTabs .tab-btn").forEach((b) => b.classList.toggle("active", b === btn));
      renderSectors();
    });
  });

  document.querySelectorAll("#wireTabs .tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => setWireTab(btn.dataset.wire));
  });

  document.querySelectorAll("#agentPrompts .prompt-chip").forEach((btn) => {
    btn.addEventListener("click", () => runAgentPrompt(btn.dataset.prompt));
  });

  document.getElementById("agentForm").addEventListener("submit", (e) => {
    e.preventDefault();
    const inp = document.getElementById("agentInput");
    if (!inp.value.trim()) return;
    runAgentPrompt("custom", inp.value.trim());
    inp.value = "";
  });

  document.querySelectorAll("#mobileNav button").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll("#mobileNav button").forEach((b) => b.classList.toggle("active", b === btn));
      document.getElementById("workspace").dataset.mobileTab = btn.dataset.tab;
    });
  });

  // Global keyboard shortcuts (Bloomberg velocity)
  document.addEventListener("keydown", (e) => {
    const tag = document.activeElement?.tagName;
    const isTyping = tag === "INPUT" || tag === "TEXTAREA";

    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      openCmd();
      return;
    }
    if (e.key === "Escape") {
      closeCmd();
      contextModal.classList.remove("open");
      return;
    }
    if (!isTyping && e.key === "/") {
      e.preventDefault();
      openCmd();
      return;
    }
    if (!isTyping && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      const list = getFilteredStocks();
      if (!list.length) return;
      e.preventDefault();
      const idx = list.findIndex((s) => s.symbol === state.selectedSymbol);
      const next = e.key === "ArrowDown" ? Math.min(list.length - 1, idx + 1) : Math.max(0, idx - 1);
      selectStock(list[next].symbol);
    }
  });

  // Re-render chart crisply on viewport resize
  let resizeTimer;
  window.addEventListener("resize", () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => renderHero(), 120);
  });

  // Initial render
  renderHeader();
  renderHero();
  renderTable();
  renderSectors();
  renderWire();
  runAgentPrompt("brief");
})();
