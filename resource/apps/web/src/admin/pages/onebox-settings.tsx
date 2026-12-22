import { useEffect, useState } from "react";
import type { GooseAdminApi, OneboxLimits, OneboxStatus } from "@gooseforum/client";
import { Activity, ChevronDown, RefreshCw, RotateCcw, SlidersHorizontal } from "lucide-react";
import { Button } from "@gooseforum/ui/components/button";
import { Input } from "@gooseforum/ui/components/input";
import { Spinner } from "@gooseforum/ui/components/spinner";
import type { ContentSettingsTextKey } from "../content-settings-i18n";

type Text = (key: ContentSettingsTextKey) => string;

const defaults: OneboxLimits = {
  authorPerMinute: 6,
  globalPerMinute: 60,
  hostPerMinute: 12,
  hostPerSecond: 4,
  concurrency: 4,
  requestSeconds: 8,
  captureSeconds: 12,
  cacheMinutes: 10,
  failureSeconds: 30,
  deniedSeconds: 300,
  cooldownSeconds: 60,
};

const fields = [
  ["authorPerMinute", "oneboxAuthorPerMinute", 1, 60],
  ["globalPerMinute", "oneboxGlobalPerMinute", 1, 300],
  ["hostPerMinute", "oneboxHostPerMinute", 1, 60],
  ["hostPerSecond", "oneboxHostPerSecond", 1, 10],
  ["concurrency", "oneboxConcurrency", 1, 8],
  ["requestSeconds", "oneboxRequestSeconds", 1, 15],
  ["captureSeconds", "oneboxCaptureSeconds", 1, 30],
  ["cacheMinutes", "oneboxCacheMinutes", 1, 1440],
  ["failureSeconds", "oneboxFailureSeconds", 5, 3600],
  ["deniedSeconds", "oneboxDeniedSeconds", 30, 86400],
  ["cooldownSeconds", "oneboxCooldownSeconds", 60, 3600],
] as const;

export function validLimits(limits = defaults) {
  return fields.every(([key, , min, max]) => Number.isInteger(limits[key]) && limits[key] >= min && limits[key] <= max);
}

export function OneboxSettings({ api, text, limits = defaults, onChange, disabled, revision }: {
  api: GooseAdminApi;
  text: Text;
  limits?: OneboxLimits;
  onChange: (limits: OneboxLimits) => void;
  disabled: boolean;
  revision: number;
}) {
  const [showStatus, setShowStatus] = useState(false);
  const summary = "flex cursor-pointer items-center gap-2 py-3 text-sm font-medium [&::-webkit-details-marker]:hidden";
  return (
    <div className="divide-y border-y">
      <details className="group">
        <summary className={summary}>
          <SlidersHorizontal className="size-4" />{text("oneboxPolicy")}
          <ChevronDown className="ms-auto size-4 group-open:rotate-180" />
        </summary>
        <div className="grid gap-3 pb-4">
          {fields.map(([key, label, min, max]) => (
            <div key={key} className="flex items-center justify-between gap-2">
              <label className="min-w-0 text-sm" htmlFor={`onebox-${key}`}>
                {text(label)}
                <span className="ms-2 inline-block text-xs tabular-nums text-muted-foreground">{min} - {max}</span>
              </label>
              <Input id={`onebox-${key}`} aria-label={text(label)} className="w-24 shrink-0 tabular-nums"
                type="number" min={min} max={max} required disabled={disabled} value={limits[key] || ""}
                aria-invalid={!Number.isInteger(limits[key]) || limits[key] < min || limits[key] > max}
                onChange={event => onChange({ ...limits, [key]: Number(event.target.value) })} />
            </div>
          ))}
          <Button type="button" size="sm" variant="outline" className="w-fit" disabled={disabled}
            onClick={() => onChange(defaults)}><RotateCcw />{text("oneboxReset")}</Button>
        </div>
      </details>
      <details className="group" onToggle={event => setShowStatus(event.currentTarget.open)}>
        <summary className={summary}>
          <Activity className="size-4" />{text("oneboxStatus")}
          <ChevronDown className="ms-auto size-4 group-open:rotate-180" />
        </summary>
        {showStatus && <RuntimeStatus key={revision} api={api} text={text} />}
      </details>
    </div>
  );
}

function rate(part: number, total: number) {
  return total ? `${Math.round(100 * part / total)}% (${part}/${total})` : "-";
}

function RuntimeStatus({ api, text }: { api: GooseAdminApi; text: Text }) {
  const [status, setStatus] = useState<OneboxStatus>();
  const [refresh, setRefresh] = useState(0);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(0);
  useEffect(() => {
    let active = true;
    let timer: number;
    async function load() {
      setBusy(true);
      try {
        const value = await api.settings.oneboxStatus();
        if (!active) return;
        setStatus(value);
        setNow(value.now);
        setFailed(false);
      } catch {
        if (active) setFailed(true);
      } finally {
        if (active) {
          setBusy(false);
          timer = window.setTimeout(load, 30000);
        }
      }
    }
    timer = window.setTimeout(load, 0);
    return () => { active = false; window.clearTimeout(timer); };
  }, [api, refresh]);
  useEffect(() => {
    if (!status?.cooldowns.length) return;
    const start = Date.now();
    const timer = window.setInterval(() => setNow(status.now + Date.now() - start), 1000);
    return () => window.clearInterval(timer);
  }, [status]);

  const active = status?.cooldowns.filter(item => item.until > now) ?? [];
  const local = status?.local;
  return (
    <div className="grid gap-3 pb-4 text-sm tabular-nums">
      <div className="flex items-center gap-2">
        <span>{text("oneboxRequests")}</span>
        <strong className="ms-auto whitespace-nowrap">{!failed && status ? `${status.requests} / ${status.limit}` : "-"}</strong>
        <Button type="button" variant="ghost" size="icon" title={text("oneboxRefresh")}
          aria-label={text("oneboxRefresh")} disabled={busy} onClick={() => setRefresh(v => v + 1)}>
          {busy ? <Spinner /> : <RefreshCw />}
        </Button>
      </div>
      {failed ? <p role="alert" className="text-destructive">{text("loadFailed")}</p> : status && local && <>
        <progress className="h-1.5 w-full accent-primary" aria-label={text("oneboxRequests")} max={status.limit} value={status.requests} />
        <div className="text-xs text-muted-foreground">{text("oneboxLocal")}</div>
        <dl className="grid grid-cols-[1fr_auto] gap-2 [&_dd]:text-end">
          <dt>{text("oneboxHits")}</dt><dd>{rate(local.hits, local.lookups)}</dd>
          <dt>{text("oneboxSuccess")}</dt><dd>{rate(local.successes, local.fetches)}</dd>
          <dt>{text("oneboxLimited")}</dt><dd>{local.limited}</dd>
        </dl>
        <div className="border-t pt-3 font-medium">{text("oneboxHosts")} ({active.length})</div>
        {active.length ? <ul className="max-h-52 space-y-2 overflow-auto">
          {active.map(item => <li key={item.host} className="flex items-center gap-3">
            <span className="min-w-0 flex-1 break-all">{item.host}</span>
            <span className="text-muted-foreground">HTTP {item.code}</span>
            <span className="w-14 text-end">{Math.ceil((item.until - now) / 1000)}s</span>
          </li>)}
        </ul> : <span className="text-muted-foreground">{text("oneboxNoHosts")}</span>}
      </>}
    </div>
  );
}
