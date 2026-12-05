import { useEffect, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ExternalLink, Link2, Mail, MessageCircle, Send, Trash2, Webhook } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { alertKeys } from "@/lib/api/alerts";
import {
  CHANNEL_LABEL,
  channelKeys,
  channelsApi,
  type ChannelName,
  type ChannelTestResult,
  type ChannelView,
  type ChannelsResponse,
} from "@/lib/api/channels";
import { cn } from "@/lib/utils";
import { timeAgo } from "./NotificationBell";

const ICON: Record<ChannelName, ReactNode> = {
  telegram: <Send className="h-3 w-3" />,
  email: <Mail className="h-3 w-3" />,
  whatsapp: <MessageCircle className="h-3 w-3" />,
  webhook: <Webhook className="h-3 w-3" />,
};

/** Shared query for the channel list (also used by the channel picker). */
export function useChannels() {
  return useQuery({ queryKey: channelKeys.channels, queryFn: channelsApi.list, staleTime: 30_000 });
}

function useChannelMutation<V>(fn: (v: V) => Promise<ChannelsResponse>, onDone?: (r: ChannelsResponse) => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (r) => {
      qc.setQueryData(channelKeys.channels, r);
      onDone?.(r);
    },
  });
}

function TelegramSetup({ view }: { view: ChannelView }) {
  const qc = useQueryClient();
  const [link, setLink] = useState<ChannelsResponse["link"]>();
  const start = useChannelMutation(() => channelsApi.linkTelegram(), (r) => setLink(r.link));
  // While a link is open, poll until the bot reports the chat as linked.
  useEffect(() => {
    if (!link || view.linked) return;
    const id = window.setInterval(() => void qc.invalidateQueries({ queryKey: channelKeys.channels }), 3000);
    const stop = window.setTimeout(() => window.clearInterval(id), new Date(link.expiresAt).getTime() - Date.now());
    return () => {
      window.clearInterval(id);
      window.clearTimeout(stop);
    };
  }, [link, view.linked, qc]);
  useEffect(() => {
    if (view.linked) setLink(undefined);
  }, [view.linked]);

  return (
    <div className="space-y-1">
      {link ? (
        <div className="space-y-1 rounded-[2px] border border-border bg-background/60 p-1.5 text-[10.5px]">
          <a
            href={link.deepLink}
            target="_blank"
            rel="noreferrer noopener"
            className="inline-flex items-center gap-1 font-semibold text-sky-600 hover:underline dark:text-sky-400"
          >
            <ExternalLink className="h-3 w-3" /> Open @{link.bot} and press Start
          </a>
          <p className="text-muted-foreground">
            Or send <span className="font-mono text-foreground">/start {link.code}</span> to @{link.bot}. The link works once and expires{" "}
            {new Date(link.expiresAt).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}. Waiting for Telegram…
          </p>
        </div>
      ) : (
        <Button size="xs" variant="secondary" onClick={() => start.mutate(undefined)} disabled={start.isPending}>
          <Link2 className="h-3 w-3" /> {view.linked ? "Link another chat" : "Link Telegram"}
        </Button>
      )}
      {start.isError && <p className="text-[10.5px] text-rose-500">{(start.error as Error).message}</p>}
    </div>
  );
}

function CodeSetup({ view, kind }: { view: ChannelView; kind: "email" | "whatsapp" }) {
  const [target, setTarget] = useState("");
  const [code, setCode] = useState("");
  const pending = view.settings?.pendingLabel && view.settings.codeExpiresAt;
  const send = useChannelMutation((tx: string) => channelsApi.verify(kind, tx), () => setCode(""));
  const confirm = useChannelMutation((c: string) => channelsApi.confirm(kind, c), () => {
    setCode("");
    setTarget("");
  });
  const err = (send.error ?? confirm.error) as Error | null;
  return (
    <div className="space-y-1">
      <form
        className="flex gap-1"
        onSubmit={(e) => {
          e.preventDefault();
          if (target.trim()) send.mutate(target.trim());
        }}
      >
        <Input
          value={target}
          onChange={(e) => setTarget(e.target.value)}
          type={kind === "email" ? "email" : "tel"}
          placeholder={kind === "email" ? "you@example.com" : "+94 77 123 4567"}
          className="h-6 flex-1 text-[11px]"
          aria-label={kind === "email" ? "E-mail address" : "WhatsApp number"}
        />
        <Button size="xs" variant="secondary" type="submit" disabled={!target.trim() || send.isPending}>
          {send.isPending ? "Sending…" : view.linked ? "Change" : "Send code"}
        </Button>
      </form>
      {pending && (
        <form
          className="flex items-center gap-1"
          onSubmit={(e) => {
            e.preventDefault();
            if (code.trim()) confirm.mutate(code.trim());
          }}
        >
          <span className="text-[10.5px] text-muted-foreground">Code sent to {view.settings?.pendingLabel}:</span>
          <Input
            value={code}
            onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
            inputMode="numeric"
            placeholder="123456"
            className="h-6 w-20 font-mono text-[11px]"
            aria-label="Verification code"
          />
          <Button size="xs" type="submit" disabled={code.length !== 6 || confirm.isPending}>
            Verify
          </Button>
        </form>
      )}
      {err && <p className="text-[10.5px] text-rose-500">{err.message}</p>}
    </div>
  );
}

function WebhookSetup({ view }: { view: ChannelView }) {
  const [url, setUrl] = useState("");
  const save = useChannelMutation((u: string) => channelsApi.setWebhook(u), () => setUrl(""));
  return (
    <div className="space-y-1">
      <form
        className="flex gap-1"
        onSubmit={(e) => {
          e.preventDefault();
          if (url.trim()) save.mutate(url.trim());
        }}
      >
        <Input
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          type="url"
          placeholder="https://hooks.example.com/…"
          className="h-6 flex-1 font-mono text-[11px]"
          aria-label="Webhook URL"
        />
        <Button size="xs" variant="secondary" type="submit" disabled={!url.trim() || save.isPending}>
          {view.linked ? "Replace" : "Save"}
        </Button>
      </form>
      <p className="text-[10px] text-muted-foreground">JSON POST compatible with Discord, Slack and Mattermost. Private addresses are refused.</p>
      {save.isError && <p className="text-[10.5px] text-rose-500">{(save.error as Error).message}</p>}
    </div>
  );
}

function ChannelRow({ view }: { view: ChannelView }) {
  const qc = useQueryClient();
  const [test, setTest] = useState<ChannelTestResult | null>(null);
  const s = view.settings;
  const toggle = useChannelMutation((on: boolean) => channelsApi.setEnabled(view.channel, on));
  const remove = useChannelMutation(() => channelsApi.remove(view.channel));
  const send = useMutation({
    mutationFn: () => channelsApi.test(view.channel),
    onSuccess: (r) => {
      setTest(r);
      void qc.invalidateQueries({ queryKey: channelKeys.channels });
      void qc.invalidateQueries({ queryKey: alertKeys.notifications });
    },
  });
  const state = !view.available ? "off" : view.linked ? (s?.enabled ? "on" : "paused") : "setup";
  const err = (toggle.error ?? remove.error ?? send.error) as Error | null;

  return (
    <li className="space-y-1 px-2.5 py-2">
      <div className="flex items-center gap-1.5">
        <span
          className={cn(
            "h-1.5 w-1.5 shrink-0 rounded-full",
            state === "on" ? "bg-emerald-500" : state === "paused" ? "bg-amber-500" : "bg-muted-foreground/40"
          )}
        />
        <span className="inline-flex items-center gap-1 text-[11.5px] font-semibold text-foreground">
          {ICON[view.channel]} {CHANNEL_LABEL[view.channel]}
        </span>
        {view.provider && view.channel === "whatsapp" && (
          <span className="font-mono text-[9.5px] uppercase text-muted-foreground">via {view.provider}</span>
        )}
        <span className="min-w-0 truncate font-mono text-[10.5px] text-muted-foreground">{view.linked ? s?.label : ""}</span>
        {view.linked && (
          <div className="ml-auto flex shrink-0 items-center gap-0.5">
            <Button size="xs" variant="ghost" className="h-5 px-1.5" onClick={() => send.mutate()} disabled={send.isPending || !s?.enabled}>
              {send.isPending ? "Sending…" : "Test"}
            </Button>
            <Button size="xs" variant="ghost" className="h-5 px-1.5" onClick={() => toggle.mutate(!s?.enabled)} disabled={toggle.isPending}>
              {s?.enabled ? "Pause" : "Resume"}
            </Button>
            <button
              type="button"
              title="Remove this channel"
              onClick={() => remove.mutate(undefined)}
              disabled={remove.isPending}
              className="rounded-[2px] p-1 text-muted-foreground hover:bg-accent hover:text-rose-500"
            >
              <Trash2 className="h-3 w-3" />
            </button>
          </div>
        )}
      </div>
      {!view.available ? (
        <p className="text-[10.5px] text-muted-foreground">{view.reason ?? "Not available on this server."}</p>
      ) : (
        <>
          {view.channel === "telegram" && <TelegramSetup view={view} />}
          {(view.channel === "email" || view.channel === "whatsapp") && <CodeSetup view={view} kind={view.channel} />}
          {view.channel === "webhook" && <WebhookSetup view={view} />}
          {view.channel === "whatsapp" && !view.linked && (
            <p className="text-[10px] text-muted-foreground">
              WhatsApp only delivers alerts outside a 24-hour chat window when the server has an approved message template.
            </p>
          )}
        </>
      )}
      {s && view.linked && (s.lastError || s.lastStatus) && (
        <p className={cn("break-words text-[10px]", s.lastError ? "text-rose-500" : "text-muted-foreground")}>
          {s.lastError ? `Last error: ${s.lastError}` : s.lastStatus}
          {s.lastSuccessAt && !s.lastError ? "" : s.lastSuccessAt ? ` · last success ${timeAgo(s.lastSuccessAt)}` : ""}
        </p>
      )}
      {s && !view.linked && s.lastError && <p className="break-words text-[10px] text-rose-500">{s.lastError}</p>}
      {test && (
        <p className={cn("break-words text-[10.5px]", test.ok ? "text-emerald-600 dark:text-emerald-400" : "text-rose-500")}>
          {test.ok ? `Test sent (${test.detail ?? "ok"}).` : `Test failed: ${test.error}`}
        </p>
      )}
      {err && <p className="text-[10.5px] text-rose-500">{err.message}</p>}
    </li>
  );
}

/** Per-user external channels: link or verify, pause, remove and test. */
export function ChannelsPanel() {
  const q = useChannels();
  if (q.isLoading) return <p className="px-2.5 py-2 text-[11px] text-muted-foreground">Loading channels…</p>;
  if (q.isError) return <p className="px-2.5 py-2 text-[11px] text-rose-500">Could not load channels: {(q.error as Error).message}</p>;
  const list = q.data?.channels ?? [];
  if (list.length === 0) return <p className="px-2.5 py-2 text-[11px] text-muted-foreground">No channels available.</p>;
  return (
    <div>
      <ul className="divide-y divide-border/50">
        {list.map((v) => (
          <ChannelRow key={v.channel} view={v} />
        ))}
      </ul>
      <p className="border-t border-border px-2.5 py-1.5 text-[10px] leading-snug text-muted-foreground">
        Choose channels per alert rule or keyword monitor. Delivery runs in the background with retries; at most {q.data?.maxPerHour ?? 30}{" "}
        messages per channel per hour. Every attempt is shown in the history.
      </p>
    </div>
  );
}

/** Compact channel toggles for a rule or monitor form. */
export function ChannelPicker({
  value,
  onChange,
  disabled,
  compact,
}: {
  value: ChannelName[];
  onChange: (next: ChannelName[]) => void;
  disabled?: boolean;
  compact?: boolean;
}) {
  const q = useChannels();
  const views = q.data?.channels ?? [];
  return (
    <div className="flex flex-wrap gap-1">
      {views.map((v) => {
        const on = value.includes(v.channel);
        const usable = v.available;
        const hint = !v.available
          ? v.reason ?? "Not configured on this server"
          : !v.linked
            ? "Not linked yet: set it up under Channels (deliveries are skipped until then)"
            : v.settings?.enabled
              ? `Deliver to ${v.settings?.label ?? CHANNEL_LABEL[v.channel]}`
              : "Channel paused";
        return (
          <button
            key={v.channel}
            type="button"
            title={hint}
            disabled={disabled || (!usable && !on)}
            onClick={() => onChange(on ? value.filter((c) => c !== v.channel) : [...value, v.channel])}
            className={cn(
              "inline-flex items-center gap-1 rounded-[2px] border px-1.5 font-mono uppercase tracking-wide disabled:opacity-40",
              compact ? "h-[18px] text-[9px]" : "h-6 text-[10px]",
              on ? "border-primary/50 bg-primary/15 text-primary" : "border-border text-muted-foreground hover:text-foreground",
              on && !v.linked && "border-dashed"
            )}
          >
            {ICON[v.channel]}
            {CHANNEL_LABEL[v.channel]}
            {on && !v.linked && <span className="normal-case">(not linked)</span>}
          </button>
        );
      })}
      {q.isError && <span className="text-[10px] text-rose-500">Channels unavailable</span>}
    </div>
  );
}
