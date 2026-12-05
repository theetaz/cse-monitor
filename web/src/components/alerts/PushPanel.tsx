import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellOff, BellRing, Download, Send, Smartphone, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { alertKeys, alertsApi, type PushTestResponse } from "@/lib/api/alerts";
import { currentPushSubscription, disablePush, enablePush, notificationPermission, pushSupported } from "@/lib/push";
import { useInstallPrompt } from "@/lib/pwa";
import { timeAgo } from "./NotificationBell";

function deviceName(ua?: string): string {
  if (!ua) return "Unknown browser";
  const os = /iPhone|iPad/.test(ua) ? "iOS" : /Android/.test(ua) ? "Android" : /Mac OS X/.test(ua) ? "macOS" : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : "";
  const br = /Edg\//.test(ua) ? "Edge" : /Firefox\//.test(ua) ? "Firefox" : /Chrome\//.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : "Browser";
  return os ? `${br} on ${os}` : br;
}

/** Web Push on this device, the user's registered devices, test send and app install. */
export function PushPanel() {
  const qc = useQueryClient();
  const config = useQuery({ queryKey: alertKeys.pushConfig, queryFn: alertsApi.pushConfig, staleTime: 5 * 60_000 });
  const devices = useQuery({ queryKey: alertKeys.devices, queryFn: alertsApi.devices, staleTime: 30_000 });
  const [endpoint, setEndpoint] = useState<string | null>(null);
  const [permission, setPermission] = useState(notificationPermission());
  const [testResult, setTestResult] = useState<PushTestResponse | null>(null);
  const install = useInstallPrompt();
  const supported = pushSupported();

  useEffect(() => {
    let live = true;
    void currentPushSubscription().then((s) => live && setEndpoint(s?.endpoint ?? null));
    return () => {
      live = false;
    };
  }, []);

  const refresh = () => {
    setPermission(notificationPermission());
    void qc.invalidateQueries({ queryKey: alertKeys.devices });
  };

  const enable = useMutation({
    mutationFn: async () => {
      if (!config.data?.publicKey) throw new Error("Push is not configured on the server.");
      const sub = await enablePush(config.data.publicKey);
      return sub.endpoint;
    },
    onSuccess: (ep) => {
      setEndpoint(ep);
      refresh();
    },
    onSettled: () => setPermission(notificationPermission()),
  });
  const disable = useMutation({
    mutationFn: disablePush,
    onSuccess: () => {
      setEndpoint(null);
      refresh();
    },
  });
  const remove = useMutation({ mutationFn: alertsApi.removeDevice, onSuccess: refresh });
  const test = useMutation({
    mutationFn: (deviceId?: number) => alertsApi.testPush(deviceId),
    onSuccess: (r) => {
      setTestResult(r);
      refresh();
      void qc.invalidateQueries({ queryKey: alertKeys.notifications });
    },
  });

  const list = devices.data?.devices ?? [];
  const enabledOnServer = config.data?.enabled ?? false;
  const subscribedHere = Boolean(endpoint);

  return (
    <div className="space-y-2.5 text-[11px]">
      <div className="space-y-1.5">
        <div className="flex items-center justify-between gap-2">
          <span className="font-semibold text-foreground">This device</span>
          <span className="font-mono text-[10px] text-muted-foreground">
            {!supported ? "push unsupported" : subscribedHere ? "subscribed" : permission === "denied" ? "blocked" : "not subscribed"}
          </span>
        </div>
        {config.isLoading ? (
          <p className="text-muted-foreground">Checking push configuration…</p>
        ) : config.isError ? (
          <p className="text-rose-500">Could not read push configuration: {(config.error as Error).message}</p>
        ) : !enabledOnServer ? (
          <p className="text-muted-foreground">
            Push is switched off on this server{config.data?.reason ? `: ${config.data.reason}` : "."} In-app notifications and webhooks still work.
          </p>
        ) : !supported ? (
          <p className="text-muted-foreground">
            This browser cannot receive web push.
            {install.ios && !install.installed ? " On iPhone and iPad, add the app to the Home Screen first (Share → Add to Home Screen), then enable push from the installed app." : ""}
          </p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {subscribedHere ? (
              <Button size="xs" variant="outline" onClick={() => disable.mutate()} disabled={disable.isPending}>
                <BellOff className="h-3 w-3" /> Turn off on this device
              </Button>
            ) : (
              <Button size="xs" variant="default" onClick={() => enable.mutate()} disabled={enable.isPending || permission === "denied"}>
                <BellRing className="h-3 w-3" /> {enable.isPending ? "Enabling…" : "Enable push on this device"}
              </Button>
            )}
            <Button size="xs" variant="outline" onClick={() => test.mutate(undefined)} disabled={test.isPending}>
              <Send className="h-3 w-3" /> {test.isPending ? "Sending…" : "Send test"}
            </Button>
          </div>
        )}
        {permission === "denied" && enabledOnServer && (
          <p className="text-amber-600 dark:text-amber-400">Notifications are blocked for this site. Allow them in the browser's site settings, then reload.</p>
        )}
        {enable.isError && <p className="text-rose-500">{(enable.error as Error).message}</p>}
        {test.isError && <p className="text-rose-500">{(test.error as Error).message}</p>}
        {testResult && (
          <p className="text-muted-foreground">
            Test recorded in your notifications.
            {testResult.pushEnabled
              ? testResult.devices?.length
                ? ` Push: ${testResult.devices.filter((d) => d.ok).length}/${testResult.devices.length} devices accepted it${testResult.devices.some((d) => d.removed) ? "; expired devices were removed" : ""}.`
                : " No push devices are registered yet."
              : ` Push is off${testResult.reason ? ` (${testResult.reason})` : ""}.`}
          </p>
        )}
      </div>

      <div>
        <div className="mb-1 font-semibold text-foreground">Registered devices</div>
        {devices.isLoading ? (
          <p className="text-muted-foreground">Loading…</p>
        ) : devices.isError ? (
          <p className="text-rose-500">{(devices.error as Error).message}</p>
        ) : list.length === 0 ? (
          <p className="text-muted-foreground">None. Each browser or installed app you enable appears here (up to 10).</p>
        ) : (
          <ul className="divide-y divide-border/50 border border-border">
            {list.map((d) => (
              <li key={d.id} className="flex items-center gap-2 px-2 py-1">
                <Smartphone className="h-3 w-3 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <div className="truncate">{deviceName(d.userAgent)}</div>
                  <div className="truncate font-mono text-[9.5px] text-muted-foreground">
                    {d.endpointHost} · added {timeAgo(d.createdAt)}
                    {d.lastSuccessAt ? ` · last delivered ${timeAgo(d.lastSuccessAt)}` : ""}
                    {d.failures > 0 ? ` · ${d.failures} failures` : ""}
                  </div>
                </div>
                <button
                  type="button"
                  title="Send a test to this device"
                  onClick={() => test.mutate(d.id)}
                  disabled={!enabledOnServer || test.isPending}
                  className="text-muted-foreground enabled:hover:text-foreground disabled:opacity-30"
                >
                  <Send className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  title="Remove device"
                  onClick={() => remove.mutate(d.id)}
                  className="text-muted-foreground hover:text-rose-500"
                >
                  <Trash2 className="h-3 w-3" />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="border-t border-border pt-2">
        <div className="mb-1 font-semibold text-foreground">Install the app</div>
        {install.installed ? (
          <p className="text-muted-foreground">Running as an installed app.</p>
        ) : install.available ? (
          <Button size="xs" variant="outline" onClick={() => void install.install()}>
            <Download className="h-3 w-3" /> Install CSE Terminal
          </Button>
        ) : install.ios ? (
          <p className="text-muted-foreground">In Safari, tap Share, then “Add to Home Screen”. The installed app opens full screen and can receive push notifications (iOS 16.4 or later).</p>
        ) : (
          <p className="text-muted-foreground">Use your browser's “Install app” or “Add to Home screen” menu item. The app shell opens offline; market data needs a connection.</p>
        )}
      </div>
    </div>
  );
}
