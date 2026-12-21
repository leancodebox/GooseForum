import { useEffect, useState } from "react";
import type { AISettings, GooseAdminApi } from "@gooseforum/client";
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
export function useAISettings(api: GooseAdminApi, t: Text) {
  const [data, setData] = useState<AISettings>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const report = useAdminPageLoadError(loading, toast.error);
  useEffect(() => {
    let live = true;
    api.settings
      .ai()
      .then((v) => {
        if (live) setData(v);
      })
      .catch(() => {
        if (live) report(t("loadFailed"));
      })
      .finally(() => {
        if (live) setLoading(false);
      });
    return () => {
      live = false;
    };
  }, [api, t, report]);
  async function save(next: AISettings) {
    setBusy(true);
    try {
      await api.settings.saveAI(next);
      setData(await api.settings.ai());
      toast.success(t("themeApplied"));
      return true;
    } catch (e) {
      toast.error(failure(e, t));
      return false;
    } finally {
      setBusy(false);
    }
  }
  return { data, setData, loading, busy, save };
}
