import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellOff, BellRing, Download, Send, Smartphone, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { alertKeys, alertsApi, type PushTestResponse } from "@/lib/api/alerts";
import { currentPushSubscription, disablePush, enablePush, notificationPermission, pushSupported } from "@/lib/push";
import { useInstallPrompt } from "@/lib/pwa";
import { timeAgo } from "./NotificationBell";
import { t } from "@/lib/i18n";

function deviceName(ua?: string): string {
  if (!ua) return t("alerts.dev.unknownBrowser");
  const os = /iPhone|iPad/.test(ua) ? "iOS" : /Android/.test(ua) ? "Android" : /Mac OS X/.test(ua) ? "macOS" : /Windows/.test(ua) ? "Windows" : /Linux/.test(ua) ? "Linux" : "";
  const br = /Edg\//.test(ua) ? "Edge" : /Firefox\//.test(ua) ? "Firefox" : /Chrome\//.test(ua) ? "Chrome" : /Safari\//.test(ua) ? "Safari" : t("alerts.dev.browser");
  return os ? t("alerts.dev.deviceOn", { browser: br, os }) : br;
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
      if (!config.data?.publicKey) throw new Error(t("alerts.dev.notConfigured"));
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
          <span className="font-semibold text-foreground">{t("alerts.dev.thisDevice")}</span>
          <span className="font-mono text-[10px] text-muted-foreground">
            {!supported ? t("alerts.dev.st.unsupported") : subscribedHere ? t("alerts.dev.st.subscribed") : permission === "denied" ? t("alerts.dev.st.blocked") : t("alerts.dev.st.notSubscribed")}
          </span>
        </div>
        {config.isLoading ? (
          <p className="text-muted-foreground">{t("alerts.dev.checking")}</p>
        ) : config.isError ? (
          <p className="text-rose-500">{t("alerts.dev.configError", { message: (config.error as Error).message })}</p>
        ) : !enabledOnServer ? (
          <p className="text-muted-foreground">
            {config.data?.reason ? t("alerts.dev.offReason", { reason: config.data.reason }) : t("alerts.dev.off")}
          </p>
        ) : !supported ? (
          <p className="text-muted-foreground">
            {t("alerts.dev.noWebPush")}
            {install.ios && !install.installed ? ` ${t("alerts.dev.iosFirst")}` : ""}
          </p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {subscribedHere ? (
              <Button size="xs" variant="outline" onClick={() => disable.mutate()} disabled={disable.isPending}>
                <BellOff className="h-3 w-3" />{" "}{t("alerts.dev.turnOff")}</Button>
            ) : (
              <Button size="xs" variant="default" onClick={() => enable.mutate()} disabled={enable.isPending || permission === "denied"}>
                <BellRing className="h-3 w-3" /> {enable.isPending ? t("alerts.dev.enabling") : t("alerts.dev.enable")}
              </Button>
            )}
            <Button size="xs" variant="outline" onClick={() => test.mutate(undefined)} disabled={test.isPending}>
              <Send className="h-3 w-3" /> {test.isPending ? t("common.sending") : t("alerts.dev.sendTest")}
            </Button>
          </div>
        )}
        {permission === "denied" && enabledOnServer && (
          <p className="text-amber-600 dark:text-amber-400">{t("alerts.dev.blockedHint")}</p>
        )}
        {enable.isError && <p className="text-rose-500">{(enable.error as Error).message}</p>}
        {test.isError && <p className="text-rose-500">{(test.error as Error).message}</p>}
        {testResult && (
          <p className="text-muted-foreground">
            {t("alerts.dev.testRecorded")}{" "}
            {testResult.pushEnabled
              ? testResult.devices?.length
                ? `${t("alerts.dev.testAccepted", { ok: testResult.devices.filter((d) => d.ok).length, total: testResult.devices.length })}${testResult.devices.some((d) => d.removed) ? ` ${t("alerts.dev.expiredRemoved")}` : ""}`
                : t("alerts.dev.noDevices")
              : testResult.reason
                ? t("alerts.dev.pushOffReason", { reason: testResult.reason })
                : t("alerts.dev.pushOff")}
          </p>
        )}
      </div>

      <div>
        <div className="mb-1 font-semibold text-foreground">{t("alerts.dev.registered")}</div>
        {devices.isLoading ? (
          <p className="text-muted-foreground">{t("alerts.loading")}</p>
        ) : devices.isError ? (
          <p className="text-rose-500">{(devices.error as Error).message}</p>
        ) : list.length === 0 ? (
          <p className="text-muted-foreground">{t("alerts.dev.none")}</p>
        ) : (
          <ul className="divide-y divide-border/50 border border-border">
            {list.map((d) => (
              <li key={d.id} className="flex items-center gap-2 px-2 py-1">
                <Smartphone className="h-3 w-3 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <div className="truncate">{deviceName(d.userAgent)}</div>
                  <div className="truncate font-mono text-[9.5px] text-muted-foreground">
                    {d.endpointHost} · {t("alerts.dev.added", { ago: timeAgo(d.createdAt) })}
                    {d.lastSuccessAt ? ` · ${t("alerts.dev.lastDelivered", { ago: timeAgo(d.lastSuccessAt) })}` : ""}
                    {d.failures > 0 ? ` · ${t("alerts.dev.failures", { count: d.failures })}` : ""}
                  </div>
                </div>
                <button
                  type="button"
                  title={t("alerts.dev.testDevice")}
                  onClick={() => test.mutate(d.id)}
                  disabled={!enabledOnServer || test.isPending}
                  className="text-muted-foreground enabled:hover:text-foreground disabled:opacity-30"
                >
                  <Send className="h-3 w-3" />
                </button>
                <button
                  type="button"
                  title={t("alerts.dev.remove")}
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
        <div className="mb-1 font-semibold text-foreground">{t("alerts.dev.installTitle")}</div>
        {install.installed ? (
          <p className="text-muted-foreground">{t("alerts.dev.installed")}</p>
        ) : install.available ? (
          <Button size="xs" variant="outline" onClick={() => void install.install()}>
            <Download className="h-3 w-3" />{" "}{t("help.app.install")}</Button>
        ) : install.ios ? (
          <p className="text-muted-foreground">{t("alerts.dev.iosInstall")}</p>
        ) : (
          <p className="text-muted-foreground">{t("alerts.dev.otherInstall")}</p>
        )}
      </div>
    </div>
  );
}
