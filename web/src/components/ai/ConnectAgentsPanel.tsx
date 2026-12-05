import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Copy, KeyRound, Plug, ShieldCheck, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { agentsApi, mcpEndpoint, type APIToken } from "@/lib/api/agents";
import { cn } from "@/lib/utils";
import { t } from "@/lib/i18n";

// "Connect agents" (roadmap 3.1): personal API tokens for MCP clients and copy-ready client
// configurations for the /mcp endpoint. Tokens are shown once and stored only as hashes.

type Client = "desktop" | "code" | "stdio" | "other";

const CLIENTS: { id: Client; label: string }[] = [
  { id: "desktop", label: "Claude Desktop" },
  { id: "code", label: "Claude Code" },
  { id: "stdio", get label() { return t("ai.client.binary"); } },
  { id: "other", get label() { return t("ai.client.other"); } },
];

const TOKEN_PLACEHOLDER = "csm_YOUR_TOKEN";

function snippet(client: Client, endpoint: string, token: string): string {
  const base = endpoint.replace(/\/api\/v1\/mcp$/, "");
  const insecure = endpoint.startsWith("http://") && !/\/\/(localhost|127\.0\.0\.1)[:/]/.test(endpoint);
  switch (client) {
    case "desktop":
      return JSON.stringify(
        {
          mcpServers: {
            "cse-monitor": {
              command: "npx",
              args: ["-y", "mcp-remote", endpoint, "--header", "Authorization:${AUTH_HEADER}", ...(insecure ? ["--allow-http"] : [])],
              env: { AUTH_HEADER: `Bearer ${token}` },
            },
          },
        },
        null,
        2
      );
    case "code":
      return `claude mcp add --transport http cse-monitor ${endpoint} \\\n  --header "Authorization: Bearer ${token}"`;
    case "stdio":
      return [
        "# build once from the repository",
        "cd backend && go build -o cse-monitor-mcp ./cmd/mcp",
        "",
        "# claude_desktop_config.json",
        JSON.stringify(
          {
            mcpServers: {
              "cse-monitor": {
                command: "/absolute/path/to/cse-monitor-mcp",
                env: { CSE_MONITOR_URL: base, CSE_MONITOR_TOKEN: token },
              },
            },
          },
          null,
          2
        ),
      ].join("\n");
    case "other":
      return [
        `Endpoint:   ${endpoint}`,
        "Transport:  Streamable HTTP (POST, JSON responses, no session)",
        `Header:     Authorization: Bearer ${token}`,
        "",
        "# quick test",
        `curl -s ${endpoint} -H "Authorization: Bearer ${token}" \\`,
        `  -H "Content-Type: application/json" -H "Accept: application/json, text/event-stream" \\`,
        `  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'`,
      ].join("\n");
  }
}

function CopyButton({ text, label = t("calendar.copy") }: { text: string; label?: string }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      size="xs"
      variant="outline"
      onClick={async () => {
        try {
          await navigator.clipboard?.writeText(text);
          setDone(true);
          setTimeout(() => setDone(false), 1500);
        } catch {
          // clipboard blocked: the text stays selectable
        }
      }}
    >
      {done ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
      {done ? t("calendar.copied") : label}
    </Button>
  );
}

function fmtDate(s?: string | null): string {
  return s ? s.slice(0, 16).replace("T", " ") : "never";
}

function tokenState(tx: APIToken): { label: string; live: boolean } {
  if (tx.revokedAt) return { label: `revoked ${fmtDate(tx.revokedAt).slice(0, 10)}`, live: false };
  if (tx.expiresAt && new Date(tx.expiresAt) < new Date()) return { label: "expired", live: false };
  return { label: tx.expiresAt ? `expires ${tx.expiresAt.slice(0, 10)}` : t("ai.noExpiry"), live: true };
}

export function ConnectAgentsPanel({ className }: { className?: string }) {
  const qc = useQueryClient();
  const infoQ = useQuery({ queryKey: ["mcp-info"], queryFn: agentsApi.mcpInfo, staleTime: 5 * 60_000 });
  const tokensQ = useQuery({ queryKey: ["api-tokens"], queryFn: agentsApi.tokens, staleTime: 30_000 });
  const [name, setName] = useState("Claude Desktop");
  const [portfolio, setPortfolio] = useState(false);
  const [expires, setExpires] = useState(90);
  const [fresh, setFresh] = useState<string | null>(null);
  const [client, setClient] = useState<Client>("desktop");
  const [showTools, setShowTools] = useState(true);

  const create = useMutation({
    mutationFn: () => agentsApi.createToken(name.trim() || t("ai.mcpClient"), portfolio ? ["read", "portfolio:read"] : ["read"], expires),
    onSuccess: (res) => {
      setFresh(res.token);
      qc.invalidateQueries({ queryKey: ["api-tokens"] });
    },
  });
  const revoke = useMutation({
    mutationFn: (id: number) => agentsApi.revokeToken(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["api-tokens"] }),
  });

  const info = infoQ.data;
  const endpoint = mcpEndpoint(info);
  const code = useMemo(() => snippet(client, endpoint, fresh ?? TOKEN_PLACEHOLDER), [client, endpoint, fresh]);
  const tokens = tokensQ.data?.tokens ?? [];
  const live = tokens.filter((tx) => tokenState(tx).live);

  return (
    <div className={cn("grid grid-cols-1 gap-2.5 lg:grid-cols-[minmax(0,5fr)_minmax(0,7fr)]", className)}>
      <div className="flex min-w-0 flex-col gap-2.5">
        <div className="space-y-2 border border-border bg-card p-2.5">
          <div className="flex items-center gap-1.5 font-mono text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
            <KeyRound className="h-3.5 w-3.5" />{" "}{t("ai.tokens")}</div>
          <p className="text-[11px] leading-snug text-muted-foreground">{t("ai.tokensNote")}</p>
          {info && !info.tokensEnabled ? (
            <div className="font-mono text-[10.5px] text-amber-600 dark:text-amber-400">{t("ai.noDb", { info: info.anonymous ? t("ai.publicTools") : "" })}</div>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setFresh(null);
                create.mutate();
              }}
              className="space-y-1.5"
            >
              <div className="grid grid-cols-[minmax(0,1fr)_110px] gap-1.5">
                <Input value={name} maxLength={60} onChange={(e) => setName(e.target.value)} placeholder={t("ai.tokenName")} className="h-7 text-[11px]" />
                <select
                  value={expires}
                  onChange={(e) => setExpires(Number(e.target.value))}
                  className="h-7 border border-input bg-card px-1 font-mono text-[11px]"
                >
                  <option value={30}>{t("ai.d30")}</option>
                  <option value={90}>{t("ai.d90")}</option>
                  <option value={365}>{t("backtest.p1y")}</option>
                  <option value={0}>{t("ai.noExpiryCap")}</option>
                </select>
              </div>
              <label className="flex items-start gap-1.5 text-[11px]">
                <input type="checkbox" checked disabled className="mt-0.5 accent-sky-500" />
                <span>{t("ai.scope.market")}{" "}<span className="text-muted-foreground">{t("ai.scope.marketList")}</span>
                </span>
              </label>
              <label className="flex cursor-pointer items-start gap-1.5 text-[11px]">
                <input type="checkbox" checked={portfolio} onChange={(e) => setPortfolio(e.target.checked)} className="mt-0.5 accent-sky-500" />
                <span>{t("ai.scope.mine")}{" "}<span className="text-muted-foreground">(read-only)</span>
                </span>
              </label>
              {tokensQ.data?.guest && (
                <div className="font-mono text-[9.5px] text-amber-600 dark:text-amber-400">{t("ai.guest")}</div>
              )}
              <Button type="submit" size="xs" variant="agent" disabled={create.isPending}>
                <ShieldCheck className="h-3 w-3" /> {create.isPending ? t("calendar.creating") : t("ai.createToken")}
              </Button>
              {create.isError && <div className="font-mono text-[10px] text-rose-500">{(create.error as Error).message}</div>}
            </form>
          )}
          {fresh && (
            <div className="space-y-1 border border-emerald-500/40 bg-emerald-500/10 p-2">
              <div className="font-mono text-[10px] font-semibold text-emerald-700 dark:text-emerald-400">{t("ai.copyNow")}</div>
              <div className="flex items-center gap-1.5">
                <code className="min-w-0 flex-1 select-all break-all bg-background px-1.5 py-1 font-mono text-[10.5px]">{fresh}</code>
                <CopyButton text={fresh} />
              </div>
              <div className="font-mono text-[9.5px] text-muted-foreground">{t("ai.configIncludes")}</div>
            </div>
          )}
        </div>

        <div className="min-h-0 border border-border">
          <div className="flex items-center justify-between border-b border-border bg-muted/30 px-2 py-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground">
            <span>{t("ai.yourTokens")}</span>
            <span>{live.length} active</span>
          </div>
          {tokensQ.isLoading ? (
            <div className="space-y-1 p-2">
              <Skeleton className="h-8 w-full" />
            </div>
          ) : tokensQ.isError ? (
            <div className="p-2 font-mono text-[10px] text-rose-500">{(tokensQ.error as Error).message}</div>
          ) : tokens.length === 0 ? (
            <div className="p-2 font-mono text-[10.5px] text-muted-foreground">{t("ai.noTokens")}</div>
          ) : (
            <div className="max-h-[260px] divide-y divide-border/50 overflow-y-auto">
              {tokens.map((tx) => {
                const st = tokenState(tx);
                return (
                  <div key={tx.id} className={cn("grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 px-2 py-1.5", !st.live && "opacity-55")}>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate text-[11px] font-medium">{tx.name}</span>
                        <code className="font-mono text-[9.5px] text-muted-foreground">{tx.prefix}…</code>
                        {tx.scopes.includes("portfolio:read") && <Badge variant="amber">portfolio</Badge>}
                      </div>
                      <div className="font-mono text-[9px] text-muted-foreground">{t("ai.tokenMeta", { createdAt: fmtDate(tx.createdAt).slice(0, 10), lastUsedAt: fmtDate(tx.lastUsedAt), label: st.label })}</div>
                    </div>
                    {st.live && (
                      <button
                        type="button"
                        onClick={() => revoke.mutate(tx.id)}
                        disabled={revoke.isPending}
                        className="inline-flex items-center gap-1 border border-border px-1.5 py-0.5 font-mono text-[9.5px] text-muted-foreground hover:border-rose-500/50 hover:text-rose-500"
                      >
                        <Trash2 className="h-3 w-3" />{" "}{t("ai.revoke")}</button>
                    )}
                  </div>
                );
              })}
            </div>
          )}
          {revoke.isError && <div className="p-2 font-mono text-[10px] text-rose-500">{(revoke.error as Error).message}</div>}
        </div>
      </div>

      <div className="flex min-w-0 flex-col gap-2.5">
        <div className="space-y-2 border border-border bg-card p-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 font-mono text-[10.5px] font-semibold uppercase tracking-wider text-muted-foreground">
              <Plug className="h-3.5 w-3.5" />{" "}{t("ai.connectClient")}</div>
            {infoQ.isLoading ? (
              <Skeleton className="h-4 w-48" />
            ) : (
              <code className="select-all font-mono text-[10.5px] text-sky-600 dark:text-sky-400">{endpoint}</code>
            )}
          </div>
          <div className="flex flex-wrap gap-1">
            {CLIENTS.map((c) => (
              <button
                key={c.id}
                type="button"
                onClick={() => setClient(c.id)}
                className={cn(
                  "border px-2 py-0.5 font-mono text-[10px]",
                  client === c.id ? "border-sky-500 bg-sky-500/10 text-sky-600 dark:text-sky-400" : "border-border text-muted-foreground hover:text-foreground"
                )}
              >
                {c.label}
              </button>
            ))}
          </div>
          <div className="relative">
            <pre className="max-h-[300px] overflow-auto border border-border bg-background p-2 font-mono text-[10.5px] leading-snug">{code}</pre>
            <div className="absolute right-1.5 top-1.5">
              <CopyButton text={code} />
            </div>
          </div>
          <div className="font-mono text-[9.5px] leading-snug text-muted-foreground">
            {client === "desktop" &&
              t("ai.help.desktop")}
            {client === "code" && t("ai.help.code")}
            {client === "stdio" &&
              t("ai.help.binary")}
            {client === "other" && t("ai.help.other")}
            {!fresh && t("ai.help.replace")}
          </div>
        </div>
      </div>
      <div className="border border-border lg:col-span-2">
        <button
          type="button"
          onClick={() => setShowTools((v) => !v)}
          className="flex w-full items-center justify-between border-b border-border bg-muted/30 px-2 py-1 font-mono text-[9.5px] uppercase tracking-wider text-muted-foreground hover:text-foreground"
        >
          <span>{t("ai.toolsTitle", { info: info?.tools.length ?? "…" })}</span>
          <span>{showTools ? t("common.hide") : t("common.show")}</span>
        </button>
        {showTools &&
          (infoQ.isError ? (
            <div className="p-2 font-mono text-[10px] text-rose-500">{(infoQ.error as Error).message}</div>
          ) : (
            <div className="grid grid-cols-1 gap-px bg-border/50 md:grid-cols-2 2xl:grid-cols-3">
              {(info?.tools ?? []).map((tx) => (
                <div key={tx.name} className="grid grid-cols-[150px_minmax(0,1fr)] gap-2 bg-background px-2 py-1 text-[10.5px]">
                  <span className="font-mono text-foreground">
                    {tx.name}
                    {tx.scope !== "read" && <Badge variant="amber" className="ml-1">portfolio</Badge>}
                  </span>
                  <span className="text-muted-foreground">{tx.description}</span>
                </div>
              ))}
            </div>
          ))}
        <div className="px-2 py-1 font-mono text-[9.5px] text-muted-foreground">{t("ai.toolsNote")}</div>
      </div>
    </div>
  );
}
