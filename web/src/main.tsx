/// <reference types="vite/client" />
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { App } from "./App";
import { AlertToaster } from "@/components/AlertToaster";
import { HelpPanel } from "@/components/help/HelpPanel";
import { WelcomeTour } from "@/components/help/WelcomeTour";
import { LanguageSync } from "@/components/i18n/LanguageSync";
import { WorkspaceProvider } from "@/hooks/useWorkspace";
import { registerServiceWorker } from "@/lib/pwa";
import { initI18n } from "@/lib/i18n";
import "@/lib/briefLink";
import "./index.css";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});

// The saved language (and its catalogue chunk) is applied before the first
// paint so the shell does not flash in English.
void initI18n().finally(() =>
  createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <WorkspaceProvider>
        <App />
        <AlertToaster />
        <HelpPanel />
        <WelcomeTour />
        <LanguageSync />
      </WorkspaceProvider>
    </QueryClientProvider>
  </StrictMode>
  )
);

// Offline shell and Web Push (public/sw.js). In development the worker is only
// registered on demand, when push is enabled, so it cannot cache dev assets.
if (import.meta.env.PROD) void registerServiceWorker();
