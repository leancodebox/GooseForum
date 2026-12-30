import { useEffect, useState } from "react";
import type { AISettings } from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { RefreshCw } from "lucide-react";
import { toast } from "@gooseforum/ui/components/sonner";
import type { AdminTextKey } from "../i18n";
import { useAdminPageLoadError } from "../page-ready";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectGroup,
  SelectItem,
} from "@gooseforum/ui/components/select";
type Text = (key: AdminTextKey) => string;
export function failure(e: unknown, t: Text) {
  const code = (e as { params?: { code?: string } })?.params?.code;
  return code && /^ai[A-Z]/.test(code)
    ? t(code as AdminTextKey)
    : t("saveFailed");
}
export function Choice({
  id,
  label,
  value,
  options,
  onChange,
  placeholder,
}: {
  id?: string;
  label: string;
  value: string;
  options: Record<string, string>;
  onChange: (value: string) => void;
  placeholder?: string;
}) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger id={id} className="w-full min-w-0" aria-label={label}>
        <SelectValue placeholder={placeholder || label} />
      </SelectTrigger>
      <SelectContent
        position="popper"
        align="start"
        className="max-h-[min(18rem,var(--radix-select-content-available-height))] w-(--radix-select-trigger-width) min-w-0"
      >
        <SelectGroup>
          {Object.entries(options).map(([key, name]) => (
            <SelectItem key={key} value={key} className="break-all">
              {name}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  );
}
export const providerDefaultID = "@provider-default";
export function modelOptions(data: AISettings, t: Text) {
  const options: Record<string, string> = {};
  for (const p of data.providers)
    if (p.enabled)
      for (const m of p.models)
        if (m.enabled)
          options[p.id + "|" + m.id] =
            p.name +
            " / " +
            (m.id === providerDefaultID
              ? t("aiProviderDefault")
              : m.name || m.id);
  return options;
}
export function useAISettings<T>(
  read: () => Promise<T>,
  write: (settings: T) => Promise<unknown>,
  t: Text,
) {
  const [data, setData] = useState<T>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [refreshFailed, setRefreshFailed] = useState(false);
  const report = useAdminPageLoadError(loading, toast.error);
  useEffect(() => {
    let live = true;
    read()
      .then((v) => { if (live) setData(v); })
      .catch(() => { if (live) report(t("loadFailed")); })
      .finally(() => { if (live) setLoading(false); });
    return () => { live = false; };
  }, [read, t, report]);

  async function refresh() {
    setBusy(true);
    try {
      setData(await read());
      setRefreshFailed(false);
    } catch {
      // Once committed, the previous revision cannot be submitted again.
      setData(undefined);
      setRefreshFailed(true);
    } finally {
      setBusy(false);
    }
  }

  async function save(next: T) {
    setBusy(true);
    try {
      await write(next);
    } catch (e) {
      setBusy(false);
      toast.error(failure(e, t));
      return false;
    }
    toast.success(t("themeApplied"));
    await refresh();
    return true;
  }

  const fallback = loading ? <Spinner /> : refreshFailed ? (
    <div role="alert" className="flex flex-wrap items-center gap-2 text-sm">
      {t("themeApplied")} · {t("loadFailed")}
      <Button variant="outline" disabled={busy} onClick={refresh}>
        {busy ? <Spinner /> : <RefreshCw />}{t("refreshSettings")}
      </Button>
    </div>
  ) : <p>{t("loadFailed")}</p>;
  return { data, fallback, busy, save };
}
