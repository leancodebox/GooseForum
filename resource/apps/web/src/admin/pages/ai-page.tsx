import { useConfirmation } from "@gooseforum/ui/components/confirm-dialog"
import { useState, useEffect, useRef } from "react";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@gooseforum/ui/components/dropdown-menu";
import {
  ChevronDown,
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
import { Checkbox } from "@gooseforum/ui/components/checkbox";

import {
  ItemGroup,
  Item,
  ItemContent,
  ItemActions,
  ItemMedia,
} from "@gooseforum/ui/components/item";
import {
  Empty,
  EmptyHeader,
  EmptyMedia,
  EmptyDescription,
} from "@gooseforum/ui/components/empty";
import {
  ToggleGroup,
  ToggleGroupItem,
} from "@gooseforum/ui/components/toggle-group";
import {
  TooltipProvider,
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@gooseforum/ui/components/tooltip";
import { FieldError } from "@gooseforum/ui/components/field";
import {
  TabsContent,
  Tabs,
  TabsList,
  TabsTrigger,
} from "@gooseforum/ui/components/tabs";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { AdminPage } from "../components/admin-page";
import type { AdminTextKey } from "../i18n";
import {
  Choice,
  failure,
  modelOptions,
  providerDefaultID,
  useAISettings,
} from "./ai-settings";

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
export default function AIPage({
  api,
  text: t,
}: {
  api: GooseAdminApi;
  text: Text;
}) {
  const { data, loading, busy, save: persist } = useAISettings(api, t);
  const [editing, setEditing] = useState<AIProvider>();
  const [remove, setRemove] = useState<AIProvider>();
  const [probe, setProbe] = useState<AIProvider>();
  async function save(next: AISettings) {
    if (await persist(next)) {
      setEditing(undefined);
      setRemove(undefined);
    }
  }
  if (!data) return loading ? <Spinner /> : <p>{t("loadFailed")}</p>;
  const options = modelOptions(data, t);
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
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <Cpu />
              </EmptyMedia>
              <EmptyDescription>{t("aiEmpty")}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
        <TooltipProvider>
          <ItemGroup className="divide-y">
            {data.providers.map((p) => (
              <Item key={p.id} className="px-0 rounded-none">
                <ItemMedia>
                  <Server />
                </ItemMedia>
                <ItemContent className="basis-60">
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
                    {protocols[p.protocol]} · {t("aiModels")} {p.models.length}{" "}
                    · {t(p.proxy.mode === "direct" ? "aiDirect" : "aiProxy")}
                  </p>
                </ItemContent>
                <ItemActions className="gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={busy || !p.models.some((m) => m.enabled)}
                    onClick={() => setProbe(p)}
                  >
                    <PlugZap />
                    {t("testConnection")}
                  </Button>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        disabled={busy}
                        onClick={() => setEditing(p)}

                        aria-label={t("edit")}
                      >
                        <Pencil />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>{t("edit")}</TooltipContent>
                  </Tooltip>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon"
                        disabled={busy}

                        aria-label={t("remove")}
                        onClick={() => {
                          if (p.id === ref?.providerId)
                            toast.error(t("aiDefaultMissing"));
                          else setRemove(p);
                        }}
                      >
                        <Trash2 />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>{t("remove")}</TooltipContent>
                  </Tooltip>
                </ItemActions>
              </Item>
            ))}
          </ItemGroup>
        </TooltipProvider>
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
          <DialogContent
            role="alertdialog"
            showCloseButton={false}
            onInteractOutside={(e) => e.preventDefault()}
          >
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
  const { ask, confirmation } = useConfirmation()
  async function cancel() {
    if (!busy && (p === initial || await ask({ title: t("themeLeave"), cancel: t("cancel"), confirm: t("close"), destructive: true }))) close();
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
          <Field orientation="horizontal">
            <Checkbox
              id={"clear-" + label.replaceAll(" ", "-")}
              checked={!!clear}
              onCheckedChange={(v) => change("", v === true)}
            />
            <FieldLabel htmlFor={"clear-" + label.replaceAll(" ", "-")}>
              {t("aiClear")}
            </FieldLabel>
          </Field>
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
      <DialogContent className="flex h-[min(36rem,90dvh)] min-w-0 flex-col sm:max-w-2xl">
        {confirmation}
        <DialogHeader>
          <DialogTitle>{t(existing ? "aiProvider" : "aiAdd")}</DialogTitle>
          <DialogDescription className="sr-only">
            {t("aiServices")}
          </DialogDescription>
        </DialogHeader>
        <Tabs defaultValue="basic" className="min-h-0 flex-1 gap-4">
          <TabsList className="grid h-auto w-full grid-cols-3">
            {(
              [
                ["basic", "aiBasic"],
                ["models", "aiModels"],
                ["advanced", "aiAdvanced"],
              ] as const
            ).map(([key, label]) => (
              <TabsTrigger
                key={key}
                value={key}
                className="h-auto min-w-0 whitespace-normal"
              >
                {t(label)}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="min-h-0 flex-1 overflow-y-auto pb-2">
            <fieldset disabled={busy} className="min-w-0 p-1 text-sm">
              <TabsContent value="basic" className="space-y-4">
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
                      onChange={async (protocol) => {
                        const removeDefault =
                          protocol === "gemini" &&
                          p.models.some((m) => m.id === providerDefaultID);
                        if (
                          removeDefault &&
                          !await ask({ title: t("aiProtocol"), description: t("aiConfirmGemini"), cancel: t("cancel"), confirm: "Google Gemini" })
                        )
                          return;
                        setRemote([]);
                        edit({
                          protocol: protocol as AIProvider["protocol"],
                          models: removeDefault
                            ? p.models.filter((m) => m.id !== providerDefaultID)
                            : p.models,
                        });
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
                  <FieldLabel htmlFor="provider-toggle">
                    {t("active")}
                  </FieldLabel>
                </Field>
              </TabsContent>
              <TabsContent value="models" className="space-y-4">
                <section className="space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <strong>{t("aiModels")}</strong>
                    <div className="flex flex-wrap gap-2">
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button size="sm" variant="outline" disabled={busy}>
                            <Plus />
                            {t("aiAddModel")}
                            <ChevronDown />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="start" className="min-w-40">
                          <DropdownMenuItem onSelect={() => add("")}>
                            <Pencil />
                            {t("aiManualModel")}
                          </DropdownMenuItem>
                          {p.protocol !== "gemini" && (
                            <DropdownMenuItem
                              disabled={p.models.some(
                                (m) => m.id === providerDefaultID,
                              )}
                              onSelect={() => add(providerDefaultID)}
                            >
                              <Server />
                              {t("aiProviderDefault")}
                            </DropdownMenuItem>
                          )}
                        </DropdownMenuContent>
                      </DropdownMenu>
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
                      options={Object.fromEntries(
                        remaining.map((id) => [id, id]),
                      )}
                      onChange={add}
                    />
                  )}
                  {p.models.map((m, i) => (
                    <div
                      key={i}
                      className="grid min-w-0 grid-cols-2 items-end gap-2 sm:grid-cols-[1.5fr_1fr_8rem_auto]"
                    >
                      {m.id === providerDefaultID ? (
                        <div className="col-span-2 self-center text-sm font-medium">
                          {t("aiProviderDefault")}
                          <p className="text-xs font-normal text-muted-foreground">
                            {t("aiProviderDefaultHint")}
                          </p>
                        </div>
                      ) : (
                        <>
                          {field("Model ID", m.id, (id) => model(i, { id }))}
                          {field(
                            t("aiName"),
                            m.name,
                            (name) => model(i, { name }),
                            m.id,
                          )}
                        </>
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
                </section>{" "}
                <TestModel
                  api={api}
                  provider={p}
                  revision={config.revision}
                  t={t}
                />
              </TabsContent>
              <TabsContent value="advanced" className="space-y-4">
                <ToggleGroup
                  type="single"
                  variant="outline"
                  value={p.proxy.mode}
                  onValueChange={(mode) => {
                    if (mode === "direct" || mode === "custom") proxy({ mode });
                  }}
                >
                  <ToggleGroupItem value="direct">
                    {t("aiDirect")}
                  </ToggleGroupItem>
                  <ToggleGroupItem value="custom">
                    {t("aiProxy")}
                  </ToggleGroupItem>
                </ToggleGroup>
                {p.proxy.mode === "custom" && (
                  <div className="space-y-3">
                    {field(
                      "Proxy URL",
                      p.proxy.url,
                      (url) => proxy({ url }),
                      "http:// · https:// · socks5://",
                    )}
                    <div className="grid gap-3 sm:grid-cols-2">
                      {field(
                        t("storageUsername"),
                        p.proxy.username,
                        (username) => proxy({ username }),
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
                <div className="border-t pt-3">
                  <div className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {numeric("timeout", "aiTimeoutLabel", 1, 300)}
                    {numeric("concurrency", "aiConcurrency", 1, 32)}
                    {numeric("rpm", "aiRPM", 1, 600)}
                    {numeric("retries", "aiRetries", 0, 3)}
                  </div>
                </div>
              </TabsContent>
            </fieldset>
          </div>
        </Tabs>
        {error && <FieldError>{error}</FieldError>}
        <DialogFooter className="shrink-0 flex-row justify-end border-t pt-4">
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
    provider.models
      .filter((m) => m.enabled && m.id)
      .map((m) => [
        m.id,
        m.id === providerDefaultID ? t("aiProviderDefault") : m.id,
      ]),
  );
  const firstModel = Object.keys(options)[0] || "";
  const choice = Object.hasOwn(options, selected) ? selected : firstModel;
  useEffect(() => {
    requestId.current++;
    setBusy(false);
    setResult(undefined);
    setError("");
  }, [provider, choice]);
  async function test() {
    const id = ++requestId.current;
    setBusy(true);
    setResult(undefined);
    setError("");
    try {
      const next = await api.settings.testAI({
        provider,
        revision,
        modelId: choice,
      });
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
            value={choice}
            onChange={select}
          />
        </div>
        <Button variant="outline" disabled={!choice || busy} onClick={test}>
          {busy ? <Spinner /> : <PlugZap />}
          {t("testConnection")}
        </Button>
      </fieldset>
      {error && <FieldError>{error}</FieldError>}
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
