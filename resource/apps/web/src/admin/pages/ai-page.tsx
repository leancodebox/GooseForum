import { useState, useEffect, useRef } from "react";
import {
  Plus,
  Pencil,
  Trash2,
  PlugZap,
  Cpu,
  ListRestart,
  Server,
  Save,
} from "lucide-react";
import type {
  AISettings,
  AIProvider,
  AIModel,
  AIResult,
  GooseAdminApi,
} from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import { Badge } from "@gooseforum/ui/components/badge";
import { Switch } from "@gooseforum/ui/components/switch";
import { Field, FieldLabel } from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import {
  Dialog,
  DialogHeader,
  DialogTitle,
  DialogContent,
  DialogFooter,
  DialogDescription,
} from "@gooseforum/ui/components/dialog";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@gooseforum/ui/components/select";
import { Tabs, TabsList, TabsTrigger } from "@gooseforum/ui/components/tabs";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { AdminPage } from "../components/admin-page";
import type { AdminTextKey } from "../i18n";
import { useAdminPageLoadError } from "../page-ready";

const protocols = {
  chat: "OpenAI Chat Completions",
  responses: "OpenAI Responses",
  anthropic: "Anthropic Messages",
  gemini: "Google Gemini",
};
const presets: Record<string, [AIProvider["protocol"], string]> = {
  OpenAI: ["responses", "https://api.openai.com/v1"],
  Anthropic: ["anthropic", "https://api.anthropic.com/v1"],
  Gemini: ["gemini", "https://generativelanguage.googleapis.com/v1beta"],
  DeepSeek: ["chat", "https://api.deepseek.com"],
  OpenRouter: ["chat", "https://openrouter.ai/api/v1"],
  Qwen: ["chat", "https://dashscope.aliyuncs.com/compatible-mode/v1"],
  Moonshot: ["chat", "https://api.moonshot.cn/v1"],
  Zhipu: ["chat", "https://open.bigmodel.cn/api/paas/v4"],
  SiliconFlow: ["chat", "https://api.siliconflow.cn/v1"],
  Mistral: ["chat", "https://api.mistral.ai/v1"],
  xAI: ["chat", "https://api.x.ai/v1"],
  Groq: ["chat", "https://api.groq.com/openai/v1"],
  Ollama: ["chat", "http://127.0.0.1:11434/v1"],
  "LM Studio": ["chat", "http://127.0.0.1:1234/v1"],
  vLLM: ["chat", "http://127.0.0.1:8000/v1"],
};
type Text = (key: AdminTextKey) => string;
function fresh(): AIProvider {
  return {
    id: Array.from(crypto.getRandomValues(new Uint32Array(4))).join("-"),
    name: "",
    enabled: true,
    protocol: "chat",
    baseUrl: "",
    proxy: { mode: "direct" },
    models: [],
    timeout: 60,
    concurrency: 4,
    rpm: 30,
    retries: 0,
  };
}
function failure(e: unknown, t: Text) {
  const code = (e as { params?: { code?: string } })?.params?.code;
  return code && /^ai[A-Z]/.test(code)
    ? t(code as AdminTextKey)
    : t("saveFailed");
}
function Choice({
  label,
  value,
  options,
  onChange,
  placeholder,
}: {
  label: string;
  value: string;
  options: Record<string, string>;
  onChange: (value: string) => void;
  placeholder?: string;
}) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger className="w-full min-w-0" aria-label={label}>
        <SelectValue placeholder={placeholder || label} />
      </SelectTrigger>
      <SelectContent className="max-h-72 max-w-[min(90vw,32rem)]">
        {Object.entries(options).map(([key, name]) => (
          <SelectItem key={key} value={key} className="break-all">
            {name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
export default function AIPage({
  api,
  text: t,
}: {
  api: GooseAdminApi;
  text: Text;
}) {
  const [data, setData] = useState<AISettings>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState<AIProvider>();
  const [remove, setRemove] = useState<AIProvider>();
  const [probe, setProbe] = useState<AIProvider>();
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
      setEditing(undefined);
      setRemove(undefined);
      toast.success(t("themeApplied"));
    } catch (e) {
      toast.error(failure(e, t));
    } finally {
      setBusy(false);
    }
  }
  if (!data) return loading ? <Spinner /> : <p>{t("loadFailed")}</p>;
  const options: Record<string, string> = {};
  for (const p of data.providers)
    if (p.enabled)
      for (const m of p.models)
        if (m.enabled)
          options[p.id + "|" + m.id] = p.name + " / " + (m.name || m.id);
  const ref = data.defaultModel;
  const current = ref ? ref.providerId + "|" + ref.modelId : "-";
  function update(p: AIProvider) {
    if (!data) return;
    const providers = data.providers.filter((v) => v.id !== p.id);
    const i = data.providers.findIndex((v) => v.id === p.id);
    providers.splice(i < 0 ? providers.length : i, 0, p);
    void save({ ...data, providers });
  }
  return (
    <AdminPage spacing="relaxed">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold">{t("aiServices")}</h2>
        <Button size="sm" disabled={busy} onClick={() => setEditing(fresh())}>
          <Plus />
          {t("aiAdd")}
        </Button>
      </header>
      <fieldset
        disabled={busy}
        className="flex min-w-0 flex-wrap items-center justify-between gap-4 border-b pb-4"
      >
        <Field orientation="horizontal" className="w-auto">
          <Switch
            id="ai-enabled"
            checked={data.enabled}
            onCheckedChange={(enabled) => {
              if (enabled && !ref) {
                toast.error(t("aiDefaultMissing"));
                return;
              }
              void save({ ...data, enabled });
            }}
          />
          <FieldLabel htmlFor="ai-enabled">{t("aiEnable")}</FieldLabel>
        </Field>
        <div className="flex w-full min-w-0 items-center gap-3 sm:w-96">
          <span className="shrink-0 text-sm font-medium">{t("aiDefault")}</span>
          <Choice
            label={t("aiDefault")}
            value={current}
            options={{
              ...(!data.enabled ? { "-": t("aiNone") } : {}),
              ...options,
            }}
            onChange={(v) => {
              if (!v) return;
              const [providerId, modelId] = v.split("|");
              void save({
                ...data,
                defaultModel: v === "-" ? null : { providerId, modelId },
              });
            }}
          />
        </div>
      </fieldset>
      <section>
        <h3 className="mb-2 text-sm font-semibold">{t("aiProvider")}</h3>
        {!data.providers.length && (
          <div className="flex flex-col items-center gap-3 py-12 text-sm text-muted-foreground">
            <Cpu className="size-7" />
            {t("aiEmpty")}
          </div>
        )}
        <ul className="divide-y">
          {data.providers.map((p) => (
            <li key={p.id} className="flex flex-wrap items-center gap-3 py-4">
              <Server className="size-5 text-muted-foreground" />
              <div className="min-w-0 flex-1 basis-60 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium break-all">{p.name}</span>
                  <Badge variant="secondary">
                    {p.enabled ? t("pluginEnabled") : t("disabled")}
                  </Badge>
                </div>
                <p className="text-xs break-all text-muted-foreground">
                  {p.baseUrl}
                </p>
                <p className="text-xs text-muted-foreground">
                  {protocols[p.protocol]} · {t("aiModels")} {p.models.length} ·{" "}
                  {t(p.proxy.mode === "direct" ? "aiDirect" : "aiProxy")}
                </p>
              </div>
              <div className="flex items-center gap-2">
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy || !p.models.some((m) => m.enabled)}
                  onClick={() => setProbe(p)}
                >
                  <PlugZap />
                  {t("testConnection")}
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  disabled={busy}
                  onClick={() => setEditing(p)}
                  title={t("edit")}
                  aria-label={t("edit")}
                >
                  <Pencil />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  disabled={busy}
                  title={t("remove")}
                  aria-label={t("remove")}
                  onClick={() => {
                    if (p.id === ref?.providerId)
                      toast.error(t("aiDefaultMissing"));
                    else setRemove(p);
                  }}
                >
                  <Trash2 />
                </Button>
              </div>
            </li>
          ))}
        </ul>
      </section>
      {editing && (
        <ProviderDialog
          api={api}
          t={t}
          config={data}
          initial={editing}
          save={update}
          saving={busy}
          close={() => setEditing(undefined)}
        />
      )}
      {probe && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) setProbe(undefined);
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("testConnection")}</DialogTitle>
              <DialogDescription>{probe.name}</DialogDescription>
            </DialogHeader>
            <TestModel
              api={api}
              provider={probe}
              revision={data.revision}
              t={t}
            />
          </DialogContent>
        </Dialog>
      )}
      {remove && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) setRemove(undefined);
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("aiDelete")}</DialogTitle>
              <DialogDescription>{remove.name}</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setRemove(undefined)}>
                {t("cancel")}
              </Button>
              <Button
                variant="destructive"
                disabled={busy}
                onClick={() =>
                  save({
                    ...data,
                    providers: data.providers.filter((p) => p.id !== remove.id),
                  })
                }
              >
                {t("remove")}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </AdminPage>
  );
}

function ProviderDialog({
  api,
  t,
  initial,
  config,
  saving,
  close,
  save,
}: {
  api: GooseAdminApi;
  t: Text;
  initial: AIProvider;
  config: AISettings;
  saving: boolean;
  close: () => void;
  save: (v: AIProvider) => void;
}) {
  const [p, set] = useState(initial);
  const [preset, setPreset] = useState("-");
  const [remote, setRemote] = useState<string[]>([]);
  const [fetching, setFetching] = useState(false);
  const [error, setError] = useState("");
  const existing = config.providers.some((v) => v.id === initial.id);
  const busy = saving || fetching;
  const edit = (patch: Partial<AIProvider>) => {
    setError("");
    set({ ...p, ...patch });
  };
  const proxy = (patch: Partial<AIProvider["proxy"]>) =>
    edit({ proxy: { ...p.proxy, ...patch } });
  function cancel() {
    if (!busy && (p === initial || window.confirm(t("themeLeave")))) close();
  }
  function choose(key: string) {
    setPreset(key);
    setRemote([]);
    const preset = presets[key];
    edit({
      name: preset ? key : "",
      baseUrl: preset?.[1] ?? "",
      protocol: preset?.[0] ?? "chat",
      apiKey: "",
      models: [],
    });
  }
  function model(i: number, patch: Partial<AIModel>) {
    edit({
      models: p.models.map((m, index) =>
        i === index ? { ...m, ...patch } : m,
      ),
    });
  }
  function add(id: string) {
    if (id && p.models.some((m) => m.id === id)) return;
    edit({
      models: [...p.models, { id, name: "", enabled: true, maxTokens: 2048 }],
    });
  }
  async function fetchModels() {
    setFetching(true);
    setError("");
    setRemote([]);
    try {
      setRemote(
        await api.settings.aiModels({ provider: p, revision: config.revision }),
      );
    } catch (e) {
      setError(failure(e, t));
    } finally {
      setFetching(false);
    }
  }
  function field(
    label: string,
    value: string | undefined,
    change: (value: string) => void,
    placeholder = "",
  ) {
    return (
      <Field>
        <FieldLabel>{label}</FieldLabel>
        <Input
          aria-label={label}
          value={value ?? ""}
          placeholder={placeholder}
          onChange={(e) => change(e.target.value)}
        />
      </Field>
    );
  }
  function secret(
    label: string,
    value: string | undefined,
    configured: boolean | undefined,
    clear: boolean | undefined,
    change: (value: string, clear: boolean) => void,
  ) {
    return (
      <Field>
        <FieldLabel>{label}</FieldLabel>
        <Input
          type="password"
          autoComplete="new-password"
          aria-label={label}
          disabled={clear}
          value={value ?? ""}
          placeholder={configured ? t("retainSecret") : ""}
          onChange={(e) => change(e.target.value, false)}
        />
        {configured && (
          <label className="flex items-center gap-2 text-xs">
            <input
              type="checkbox"
              checked={!!clear}
              onChange={(e) => change("", e.target.checked)}
            />
            {t("aiClear")}
          </label>
        )}
      </Field>
    );
  }
  function numeric(
    key: "timeout" | "concurrency" | "rpm" | "retries",
    label: AdminTextKey,
    min: number,
    max: number,
  ) {
    return (
      <Field>
        <FieldLabel>{t(label)}</FieldLabel>
        <Input
          aria-label={t(label)}
          type="number"
          min={min}
          max={max}
          value={p[key]}
          onChange={(e) => edit({ [key]: Number(e.target.value) })}
        />
      </Field>
    );
  }
  const remaining = remote.filter((id) => !p.models.some((m) => m.id === id));
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) cancel();
      }}
    >
      <DialogContent className="flex max-h-[92dvh] min-w-0 flex-col sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t(existing ? "aiProvider" : "aiAdd")}</DialogTitle>
          <DialogDescription className="sr-only">
            {t("aiServices")}
          </DialogDescription>
        </DialogHeader>
        <div className="min-h-0 overflow-y-auto">
          <fieldset disabled={busy} className="min-w-0 space-y-4 p-1 text-sm">
            {!existing && (
              <Field>
                <FieldLabel>{t("aiPreset")}</FieldLabel>
                <Choice
                  label={t("aiPreset")}
                  value={preset}
                  onChange={choose}
                  options={{
                    "-": t("aiCustom"),
                    ...Object.fromEntries(
                      Object.keys(presets).map((k) => [k, k]),
                    ),
                  }}
                />
              </Field>
            )}
            <div className="grid min-w-0 gap-3 sm:grid-cols-2">
              {field(t("aiName"), p.name, (name) => edit({ name }))}
              <Field>
                <FieldLabel>{t("aiProtocol")}</FieldLabel>
                <Choice
                  label={t("aiProtocol")}
                  value={p.protocol}
                  options={protocols}
                  onChange={(protocol) => {
                    setRemote([]);
                    edit({ protocol: protocol as AIProvider["protocol"] });
                  }}
                />
              </Field>
            </div>
            {field(
              "Base URL",
              p.baseUrl,
              (baseUrl) => {
                setRemote([]);
                edit({ baseUrl });
              },
              "https://api.example.com/v1",
            )}
            {secret(
              "API Key",
              p.apiKey,
              p.hasKey,
              p.clearKey,
              (apiKey, clearKey) => edit({ apiKey, clearKey }),
            )}
            <Field orientation="horizontal">
              <Switch
                id="provider-toggle"
                checked={p.enabled}
                onCheckedChange={(enabled) => edit({ enabled })}
              />
              <FieldLabel htmlFor="provider-toggle">{t("active")}</FieldLabel>
            </Field>
            <section className="space-y-3 border-t pt-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <strong>{t("aiModels")}</strong>
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="outline" onClick={() => add("")}>
                    <Plus />
                    {t("aiAddModel")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!p.baseUrl || !p.name || busy}
                    onClick={fetchModels}
                  >
                    {fetching ? <Spinner /> : <ListRestart />}
                    {t("aiFetch")}
                  </Button>
                </div>
              </div>
              {!!remaining.length && (
                <Choice
                  label={t("aiAddModel")}
                  value=""
                  options={Object.fromEntries(remaining.map((id) => [id, id]))}
                  onChange={add}
                />
              )}
              {p.models.map((m, i) => (
                <div
                  key={i}
                  className="grid min-w-0 grid-cols-2 items-end gap-2 sm:grid-cols-[1.5fr_1fr_8rem_auto]"
                >
                  {field("Model ID", m.id, (id) => model(i, { id }))}
                  {field(
                    t("aiName"),
                    m.name,
                    (name) => model(i, { name }),
                    m.id,
                  )}
                  <Field>
                    <FieldLabel>{t("aiTokens")}</FieldLabel>
                    <Input
                      aria-label={t("aiTokens")}
                      type="number"
                      min={1}
                      max={131072}
                      value={m.maxTokens || ""}
                      onChange={(e) =>
                        model(i, { maxTokens: Number(e.target.value) })
                      }
                    />
                  </Field>
                  <div className="flex h-8 items-center justify-end gap-2">
                    <Switch
                      aria-label={t("active") + " " + m.id}
                      checked={m.enabled}
                      onCheckedChange={(enabled) => model(i, { enabled })}
                    />
                    <Button
                      variant="ghost"
                      size="icon"
                      title={t("remove")}
                      aria-label={t("remove") + " " + m.id}
                      onClick={() =>
                        edit({ models: p.models.filter((_, j) => i !== j) })
                      }
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </div>
              ))}
            </section>
            <Tabs
              value={p.proxy.mode}
              onValueChange={(mode) =>
                proxy({ mode: mode as "custom" | "direct" })
              }
            >
              <TabsList>
                <TabsTrigger value="direct">{t("aiDirect")}</TabsTrigger>
                <TabsTrigger value="custom">{t("aiProxy")}</TabsTrigger>
              </TabsList>
            </Tabs>
            {p.proxy.mode === "custom" && (
              <div className="space-y-3">
                {field(
                  "Proxy URL",
                  p.proxy.url,
                  (url) => proxy({ url }),
                  "http:// · https:// · socks5://",
                )}
                <div className="grid gap-3 sm:grid-cols-2">
                  {field(t("storageUsername"), p.proxy.username, (username) =>
                    proxy({ username }),
                  )}
                  {secret(
                    t("storagePassword"),
                    p.proxy.password,
                    p.proxy.hasPassword,
                    p.proxy.clearPassword,
                    (password, clearPassword) =>
                      proxy({ password, clearPassword }),
                  )}
                </div>
              </div>
            )}
            <details className="border-t pt-3">
              <summary className="cursor-pointer font-medium">
                {t("aiAdvanced")}
              </summary>
              <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
                {numeric("timeout", "aiTimeoutLabel", 1, 300)}
                {numeric("concurrency", "aiConcurrency", 1, 32)}
                {numeric("rpm", "aiRPM", 1, 600)}
                {numeric("retries", "aiRetries", 0, 3)}
              </div>
            </details>
            <TestModel
              api={api}
              provider={p}
              revision={config.revision}
              t={t}
            />
          </fieldset>
        </div>
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={cancel}>
            {t("cancel")}
          </Button>
          <Button
            disabled={busy || !p.baseUrl.trim() || !p.name.trim()}
            onClick={() => save(p)}
          >
            {saving ? <Spinner /> : <Save />}
            {t("save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
function TestModel({
  api,
  provider,
  revision,
  t,
}: {
  api: GooseAdminApi;
  provider: AIProvider;
  revision: number;
  t: Text;
}) {
  const [selected, select] = useState("");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<AIResult>();
  const requestId = useRef(0);
  const [error, setError] = useState("");
  const options = Object.fromEntries(
    provider.models.filter((m) => m.enabled && m.id).map((m) => [m.id, m.id]),
  );
  const modelId = Object.hasOwn(options, selected)
    ? selected
    : Object.keys(options)[0] || "";
  useEffect(() => {
    requestId.current++;
    setBusy(false);
    setResult(undefined);
    setError("");
  }, [provider, modelId]);
  async function test() {
    const id = ++requestId.current;
    setBusy(true);
    setResult(undefined);
    setError("");
    try {
      const next = await api.settings.testAI({ provider, revision, modelId });
      if (id === requestId.current) setResult(next);
    } catch (e) {
      if (id === requestId.current) setError(failure(e, t));
    } finally {
      if (id === requestId.current) setBusy(false);
    }
  }
  return (
    <div className="min-w-0 space-y-2">
      <fieldset
        disabled={busy}
        className="flex min-w-0 flex-wrap items-center gap-2"
      >
        <div className="min-w-0 flex-1 basis-44">
          <Choice
            label={t("aiTestModel")}
            options={options}
            value={modelId}
            onChange={select}
          />
        </div>
        <Button variant="outline" disabled={!modelId || busy} onClick={test}>
          {busy ? <Spinner /> : <PlugZap />}
          {t("testConnection")}
        </Button>
      </fieldset>
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      )}
      {result && (
        <div
          role="status"
          className="space-y-1 rounded-md bg-muted p-3 text-sm"
        >
          <div className="font-medium">
            {t("aiOK")} · {result.elapsed} ms · Token ↑ {result.inputTokens} ↓{" "}
            {result.outputTokens}
          </div>
          <p className="max-h-28 overflow-auto break-all">{result.text}</p>
        </div>
      )}
    </div>
  );
}
