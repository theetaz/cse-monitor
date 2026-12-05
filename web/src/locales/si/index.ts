// Sinhala catalogue, loaded on demand (one chunk). Machine-assisted: see docs/I18N.md.
import ai from "./ai.json";
import alerts from "./alerts.json";
import backtest from "./backtest.json";
import calendar from "./calendar.json";
import chart from "./chart.json";
import common from "./common.json";
import dashboard from "./dashboard.json";
import desks from "./desks.json";
import economics from "./economics.json";
import financials from "./financials.json";
import help from "./help.json";
import investors from "./investors.json";
import markets from "./markets.json";
import news from "./news.json";
import ownership from "./ownership.json";
import portfolio from "./portfolio.json";
import profile from "./profile.json";
import quant from "./quant.json";
import reports from "./reports.json";
import research from "./research.json";
import screener from "./screener.json";
import shell from "./shell.json";
import tour from "./tour.json";
import workflows from "./workflows.json";
import glossary from "./glossary.json";
import type { Catalogue } from "@/lib/i18n";

export const messages = { ai, alerts, backtest, calendar, chart, common, dashboard, desks, economics, financials, help, investors, markets, news, ownership, portfolio, profile, quant, reports, research, screener, shell, tour, workflows };

const catalogue: Catalogue = { messages, glossary };

export default catalogue;
