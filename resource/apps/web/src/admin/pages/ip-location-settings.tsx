import { AdminPage, AdminPageHeader } from '../components/admin-page'
import { useEffect, useRef, useState } from "react";
import {
  formatIPLocation,
  GooseClientError,
  type GooseAdminApi,
  type IPStatus,
  type IPProvider,
  type IPDatabaseKey,
} from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import { Field, FieldLabel } from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Select, SelectTrigger, SelectContent, SelectItem, SelectValue } from "@gooseforum/ui/components/select";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { ExternalLink, Save, Search, Trash2 } from "lucide-react";
import { errorMessage } from "../error-message";
import { useAdminPageReady } from "../page-ready";
import type { SystemSettingsTextKey } from "../system-settings-i18n";

const files: Record<IPDatabaseKey, string> = {
  city: "GeoLite2 / GeoIP2 City",
  network: "ASN / ISP",
  v4: "IPv4",
  v6: "IPv6",
};
const slots: Record<IPProvider, IPDatabaseKey[]> = {
  "": [],
  maxmind: ["city", "network"],
  ip2region: ["v4", "v6"],
};
type Props = { api: GooseAdminApi; text: (key: SystemSettingsTextKey) => string; locale: string };

export default function IPLocationSettingsPage({ api, text, locale }: Props) {
  const inputs = useRef<Partial<Record<IPDatabaseKey, HTMLInputElement | null>>>({});
  const [status, setStatus] = useState<IPStatus>();
  const [failed, setFailed] = useState(false);
  const [provider, setProvider] = useState<IPProvider>("");
  const [changes, setChanges] = useState<Partial<Record<IPDatabaseKey, File | null>>>({});
  const [busy, setBusy] = useState(false);
  const [ip, setIP] = useState("");
  const [result, setResult] = useState("");
  const revision = status?.revision;
  const loading = status?.state === "loading";
  useAdminPageReady(!status && !failed, failed && !status ? text("loadFailed") : undefined);

  useEffect(() => {
    if (revision !== undefined && !loading) return;
    let disposed = false;
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      try {
        const next = await api.settings.ipLocation();
        if (disposed) return;
        setStatus(next);
        setProvider(next.provider);
        setFailed(false);
        if (next.state === "loading") timer = setTimeout(load, 1500);
      } catch {
        if (disposed) return;
        setFailed(true);
        if (loading) timer = setTimeout(load, 5000);
      }
    }
    if (loading) timer = setTimeout(load, 1500);
    else void load();
    return () => {
      disposed = true;
      clearTimeout(timer);
    };
  }, [api, revision, loading]);

  const hasFile = (key: IPDatabaseKey) => (key in changes ? !!changes[key] : !!status?.files?.[key]);
  const missing =
    provider === "maxmind" ? !hasFile("city") : provider === "ip2region" && !hasFile("v4") && !hasFile("v6");
  const dirty = provider !== status?.provider || Object.keys(changes).length > 0;

  async function save() {
    if (!status) return;
    const data = new FormData();
    data.set("provider", provider || "off");
    data.set("revision", status.revision);
    for (const key of slots[provider]) {
      const value = changes[key];
      if (value) data.set(key, value);
      else if (value === null) data.set("remove_" + key, "1");
    }
    setBusy(true);
    try {
      setStatus(await api.settings.saveIPLocation(data));
      setChanges({});
      setResult("");
      toast.success(text("saved"));
    } catch (e) {
      const code = e instanceof GooseClientError ? e.status : 0;
      toast.error(
        code === 409
          ? text("ipConflict")
          : code === 400 || code === 413
            ? text("ipInvalid")
            : errorMessage(e, text("saveFailed")),
      );
    } finally {
      setBusy(false);
    }
  }

  async function test() {
    setBusy(true);
    setResult("");
    try {
      setResult(formatIPLocation(await api.settings.testIPLocation(ip.trim()), locale) || text("ipUnknown"));
    } catch (e) {
      toast.error(errorMessage(e, text("loadFailed")));
    } finally {
      setBusy(false);
    }
  }

  const state = { off: "ipOff", ready: "ipReady", loading: "ipLoading", error: "ipError" } as const;
  return (
    <AdminPage spacing="relaxed">
      <AdminPageHeader title={text("ipLocation")}>
        {status && (
          <Button size="sm" disabled={busy || loading || missing || (!dirty && status.state !== "error")} onClick={save}>
            {busy && dirty ? <Spinner /> : <Save />}
            {text("save")}
          </Button>
        )}
      </AdminPageHeader>
      {failed && !status && <span className="text-sm text-destructive">{text("loadFailed")}</span>}
      {status && (
        <fieldset disabled={busy || loading} className="grid min-w-0 gap-x-8 gap-y-5 lg:grid-cols-2">
          <div className="flex flex-wrap items-center gap-3 lg:col-span-2">
            <FieldLabel htmlFor="ip-source" className="shrink-0">
              {text("ipProvider")}
            </FieldLabel>
            <Select
              disabled={busy || loading}
              value={provider || "off"}
              onValueChange={(v) => {
                setProvider(v === "maxmind" || v === "ip2region" ? v : "");
                setChanges({});
                setResult("");
              }}
            >
              <SelectTrigger id="ip-source" className="w-40">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="off">{text("ipOff")}</SelectItem>
                <SelectItem value="maxmind">MaxMind</SelectItem>
                <SelectItem value="ip2region">ip2region</SelectItem>
              </SelectContent>
            </Select>
            {!dirty && (
              <span
                role="status"
                className={failed || status.state === "error" ? "text-sm text-destructive" : "text-sm text-muted-foreground"}
              >
                {text(failed ? "loadFailed" : state[status.state])}
                {status.updatedAt > 0 && " · " + new Date(status.updatedAt).toLocaleString(locale)}
              </span>
            )}
          </div>
          {slots[provider].map((key) => {
            const saved = status.files?.[key];
            return (
              <Field key={key + status.revision} className="min-w-0">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <FieldLabel htmlFor={"ip-" + key} className="flex-wrap">
                    {files[key]} {key === "network" && "(" + text("ipOptional") + ")"}
                    <span className="text-xs text-muted-foreground">
                      {provider === "maxmind" ? ".mmdb" : ".xdb"} · ≤ 128 MiB
                    </span>
                  </FieldLabel>
                  <a
                    className="inline-flex items-center gap-1 text-sm text-primary hover:underline"
                    href={provider === "maxmind"
                      ? "https://www.maxmind.com/en/accounts/current/geoip/downloads"
                      : "https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/ip2region_" + key + ".xdb"}
                    target="_blank"
                    rel="noopener noreferrer"
                    aria-label={files[key] + " · " + text("ipDownload")}
                  >
                    {text("ipDownload")} <ExternalLink className="size-3.5" />
                  </a>
                </div>
                {saved && changes[key] === undefined && (
                  <span className="break-all text-xs text-muted-foreground">
                    {saved.name} · {(saved.size / 1048576).toFixed(1)} MiB · {saved.digest.slice(0, 10)}
                  </span>
                )}
                <div className="flex min-w-0 items-center gap-2">
                  <Input
                    ref={(input) => {
                      inputs.current[key] = input;
                    }}
                    id={"ip-" + key}
                    className="min-w-0"
                    type="file"
                    accept={provider === "maxmind" ? ".mmdb" : ".xdb"}
                    onChange={(event) => {
                      const file = event.target.files?.[0];
                      if (!file) return;
                      if (!file.size || file.size > 128 * 1024 * 1024) {
                        toast.error(text("ipInvalid"));
                        event.target.value = "";
                        const next = { ...changes };
                        delete next[key];
                        setChanges(next);
                        return;
                      }
                      setChanges({ ...changes, [key]: file });
                      setResult("");
                    }}
                  />
                  {hasFile(key) && (key !== "city" || changes[key]) && (
                    <Button
                      size="icon"
                      variant="ghost"
                      title={text("remove")}
                      aria-label={text("remove") + " " + files[key]}
                      onClick={() => {
                        const input = inputs.current[key];
                        if (input) input.value = "";
                        const next = { ...changes };
                        if (changes[key]) delete next[key];
                        else next[key] = null;
                        setChanges(next);
                        setResult("");
                      }}
                    >
                      <Trash2 />
                    </Button>
                  )}
                </div>
              </Field>
            );
          })}
          {!dirty && status.state === "ready" && (
            <div className="grid gap-2 border-t pt-4 lg:col-span-2">
              <div className="flex max-w-lg gap-2">
                <Input
                  aria-label="IP"
                  value={ip}
                  placeholder="8.8.8.8"
                  onChange={(e) => {
                    setIP(e.target.value);
                    setResult("");
                  }}
                />
                <Button variant="secondary" onClick={test} disabled={!ip.trim()}>
                  <Search />
                  {text("ipTest")}
                </Button>
              </div>
              {result && <output className="break-words text-sm">{result}</output>}
            </div>
          )}
        </fieldset>
      )}
    </AdminPage>
  );
}
