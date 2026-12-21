import { useState, useEffect } from "react";
import {
  ArrowRight,
  ChevronDown,
  FlaskConical,
  Info,
  Play,
  RotateCcw,
  Save,
} from "lucide-react";
import type {
  GooseAdminApi,
  AISettings,
  TopicSummarySettings,
  TopicSummaryPreview,
} from "@gooseforum/client";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@gooseforum/ui/components/alert";
import { Button } from "@gooseforum/ui/components/button";
import { Checkbox } from "@gooseforum/ui/components/checkbox";
import {
  Collapsible,
  CollapsibleTrigger,
  CollapsibleContent,
} from "@gooseforum/ui/components/collapsible";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@gooseforum/ui/components/dialog";
import {
  Field,
  FieldLabel,
  FieldLegend,
  FieldSet,
  FieldGroup,
  FieldError,
  FieldDescription,
} from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import {
  InputGroup,
  InputGroupInput,
  InputGroupAddon,
} from "@gooseforum/ui/components/input-group";
import { Textarea } from "@gooseforum/ui/components/textarea";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { AdminPage } from "../components/admin-page";
import { useAdminPageLoadError } from "../page-ready";
import type { AdminTextKey } from "../i18n";
import { Choice, modelOptions, failure } from "./ai-settings";

type Props = { api: GooseAdminApi; text: (key: AdminTextKey) => string };
function Preview({
  api,
  text: t,
  settings,
  close,
}: Props & { settings: TopicSummarySettings; close: () => void }) {
  const [body, setBody] = useState("");
  const [result, setResult] = useState<TopicSummaryPreview>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function run() {
    setBusy(true);
    setResult(undefined);
    setError("");
    try {
      setResult(await api.settings.previewTopicSummary(settings, body));
    } catch (e) {
      setError(failure(e, t));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t("aiSummaryPreview")}</DialogTitle>
          <DialogDescription>
            {t(
              settings.method === "external"
                ? "aiSummaryExternal"
                : settings.method === "model"
                  ? "aiServices"
                  : "aiSummaryLocal",
            )}
          </DialogDescription>
        </DialogHeader>
        <Field>
          <FieldLabel htmlFor="sample">{t("aiSummaryBody")}</FieldLabel>
          <Textarea
            id="sample"
            className="min-h-40 max-h-72"
            maxLength={64000}
            disabled={busy}
            value={body}
            onChange={(e) => {
              setBody(e.target.value);
              setError("");
              setResult(undefined);
            }}
          />
          {error && <FieldError>{error}</FieldError>}
        </Field>
        {result && (
          <div
            role="status"
            className="min-w-0 space-y-2 rounded-md bg-muted p-3 text-sm"
          >
            <p className="break-words">{result.summary}</p>
            <p className="text-xs text-muted-foreground">
              {result.length} {t("aiSummaryChars")} · {result.elapsed} ms
            </p>
          </div>
        )}
        <DialogFooter>
          <Button disabled={busy || !body.trim()} onClick={run}>
            {busy ? <Spinner /> : <Play />}
            {t("aiSummaryRun")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export default function TopicSummaryPage({ api, text: t }: Props) {
  const [data, setData] = useState<TopicSummarySettings>();
  const [saved, setSaved] = useState<TopicSummarySettings>();
  const [ai, setAI] = useState<AISettings>();
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [preview, setPreview] = useState(false);
  const [aiError, setAIError] = useState(false);
  const report = useAdminPageLoadError(loading, toast.error);
  useEffect(() => {
    let live = true;
    api.settings
      .topicSummary()
      .then((v) => {
        if (live) {
          setData(v);
          setSaved(v);
        }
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
  const model = data?.method === "model";
  useEffect(() => {
    if (!model) return;
    let live = true;
    setAI(undefined);
    setAIError(false);
    api.settings
      .ai()
      .then((v) => {
        if (live) setAI(v);
      })
      .catch(() => {
        if (live) setAIError(true);
      });
    return () => {
      live = false;
    };
  }, [api, model]);
  if (!data || !saved) return loading ? <Spinner /> : <p>{t("loadFailed")}</p>;
  const s = data;
  const update = (change: Partial<TopicSummarySettings>) =>
    setData({ ...s, ...change });
  const modelKey = (ref: AISettings["defaultModel"]) =>
    ref ? ref.providerId + "|" + ref.modelId : "-";
  const options = ai ? modelOptions(ai, t) : {};
  const current = ai && options[modelKey(ai.defaultModel)];
  const external = s.method === "external";
  const modelReady = !!ai?.enabled && !!current;
  const missingModel =
    model && (!modelReady || (!!s.model && !options[modelKey(s.model)]));
  const invalidLength = s.method !== "local" && s.minLength > s.maxInput;
  const tokenChanged =
    external &&
    s.hasToken &&
    s.url.trim() !== saved.url &&
    !s.clearToken &&
    !s.token?.trim();
  const blocked = busy || missingModel || invalidLength || tokenChanged;
  const active: TopicSummarySettings = {
    ...saved,
    method: s.method,
    ...(model || external
      ? {
          minLength: s.minLength,
          maxInput: s.maxInput,
          targetLength: s.targetLength,
        }
      : {}),
    ...(model
      ? { model: s.model, modelRevision: ai?.revision, prompt: s.prompt }
      : {}),
    ...(external
      ? { url: s.url, token: s.token, clearToken: s.clearToken }
      : {}),
  };
  async function save() {
    setBusy(true);
    try {
      await api.settings.saveTopicSummary(active);
      const v = await api.settings.topicSummary();
      setData(v);
      setSaved(v);
      toast.success(t("themeApplied"));
    } catch (e) {
      toast.error(failure(e, t));
    } finally {
      setBusy(false);
    }
  }
  return (
    <AdminPage spacing="relaxed">
      <form
        className="max-w-3xl"
        onSubmit={(e) => {
          e.preventDefault();
          if (!blocked) void save();
        }}
      >
        <FieldSet disabled={busy}>
          <FieldLegend className="text-lg font-semibold">
            {t("aiSummary")}
          </FieldLegend>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="method">{t("aiSummaryMethod")}</FieldLabel>
              <Choice
                id="method"
                label={t("aiSummaryMethod")}
                value={s.method}
                options={{
                  local: t("aiSummaryLocal"),
                  model: t("aiServices"),
                  external: t("aiSummaryExternal"),
                }}
                onChange={(method) => {
                  if (!method) return;
                  update({ method: method as TopicSummarySettings["method"] });
                }}
              />
              <FieldDescription>
                {t(
                  s.method === "local"
                    ? "aiSummaryLocalHint"
                    : "aiSummaryScope",
                )}
              </FieldDescription>
            </Field>
            {model &&
              (!ai && !aiError ? (
                <Spinner />
              ) : (
                <>
                  {!modelReady && (
                    <Alert role="status">
                      <Info />
                      <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
                        <div className="min-w-0 flex-1 basis-80">
                          <AlertTitle>
                            {t(
                              aiError
                                ? "loadFailed"
                                : !ai?.enabled
                                  ? "aiInactive"
                                  : "aiDefaultMissing",
                            )}
                          </AlertTitle>
                          {!aiError && (
                            <AlertDescription>
                              {t("aiSummarySetupHint")}
                            </AlertDescription>
                          )}
                        </div>
                        <Button variant="outline" size="sm" asChild>
                          <a href="/admin/ai/providers">
                            {t("aiSummarySetup")}
                            <ArrowRight />
                          </a>
                        </Button>
                      </div>
                    </Alert>
                  )}
                  {modelReady && (
                    <Field>
                      <FieldLabel htmlFor="summary-model">
                        {t("aiSummaryModel")}
                      </FieldLabel>
                      <Choice
                        id="summary-model"
                        label={t("aiSummaryModel")}
                        value={missingModel ? "" : modelKey(s.model)}
                        options={{
                          "-": t("aiFollowDefault") + " · " + current,
                          ...options,
                        }}
                        onChange={(v) => {
                          if (!v) return;
                          const [providerId, modelId] = v.split("|");
                          update({
                            model: v === "-" ? null : { providerId, modelId },
                          });
                        }}
                      />
                      {missingModel && (
                        <FieldError>{t("aiSummaryUnavailable")}</FieldError>
                      )}
                    </Field>
                  )}
                </>
              ))}
            {external && (
              <>
                <Field>
                  <FieldLabel htmlFor="endpoint">
                    {t("storageServiceUrl")}
                  </FieldLabel>
                  <Input
                    id="endpoint"
                    type="url"
                    required
                    maxLength={2048}
                    placeholder="https://example.com/api/summary"
                    value={s.url}
                    onChange={(e) => update({ url: e.target.value, token: "" })}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="token">{t("aiSummaryToken")}</FieldLabel>
                  <Input
                    id="token"
                    type="password"
                    autoComplete="new-password"
                    maxLength={4096}
                    disabled={s.clearToken}
                    placeholder={
                      s.hasToken && !s.clearToken ? t("retainSecret") : ""
                    }
                    value={s.token || ""}
                    onChange={(e) => update({ token: e.target.value })}
                  />
                  {s.hasToken && (
                    <Field orientation="horizontal">
                      <Checkbox
                        id="clear-token"
                        checked={!!s.clearToken}
                        onCheckedChange={(v) =>
                          update({ clearToken: v === true, token: "" })
                        }
                      />
                      <FieldLabel htmlFor="clear-token">
                        {t("aiClear")}
                      </FieldLabel>
                    </Field>
                  )}
                  {tokenChanged && (
                    <FieldError>{t("aiSummaryTokenChanged")}</FieldError>
                  )}
                </Field>
              </>
            )}
            {(external || (model && modelReady)) && (
              <>
                <div className="grid items-end gap-4 sm:grid-cols-3">
                  {(
                    [
                      ["minLength", "aiMinLength", 64000],
                      ["targetLength", "aiTargetLength", 255],
                      ["maxInput", "aiMaxInput", 64000],
                    ] as const
                  ).map(([key, label, max]) => (
                    <Field key={key}>
                      <FieldLabel htmlFor={key}>{t(label)}</FieldLabel>
                      <InputGroup>
                        <InputGroupInput
                          id={key}
                          type="number"
                          min={1}
                          max={max}
                          required
                          value={s[key] || ""}
                          onChange={(e) =>
                            update({ [key]: Number(e.target.value) })
                          }
                        />
                        <InputGroupAddon align="inline-end">
                          {t("aiSummaryChars")}
                        </InputGroupAddon>
                      </InputGroup>
                    </Field>
                  ))}
                  {invalidLength && (
                    <FieldError className="sm:col-span-3">
                      {t("aiSummaryInvalid")}
                    </FieldError>
                  )}
                </div>
                {model ? (
                  <Field>
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <FieldLabel htmlFor="summary-prompt">
                        {t("aiPrompt")}
                      </FieldLabel>
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        disabled={s.prompt === s.defaultPrompt}
                        onClick={() => update({ prompt: s.defaultPrompt })}
                      >
                        <RotateCcw />
                        {t("aiPromptReset")}
                      </Button>
                    </div>
                    <Textarea
                      id="summary-prompt"
                      className="min-h-32"
                      required
                      maxLength={4000}
                      value={s.prompt}
                      onChange={(e) => update({ prompt: e.target.value })}
                    />
                  </Field>
                ) : (
                  <Collapsible>
                    <CollapsibleTrigger asChild>
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        className="group"
                      >
                        <ChevronDown className="group-data-[state=open]:rotate-180" />
                        {t("aiProtocol")}
                      </Button>
                    </CollapsibleTrigger>
                    <CollapsibleContent>
                      <pre className="mt-2 rounded-md bg-muted p-3 text-xs break-all whitespace-pre-wrap">
                        {"POST  application/json\nAuthorization: Bearer <token>\n\n" +
                          JSON.stringify({
                            content: "…",
                            maxLength: s.targetLength,
                          }) +
                          "\n\n200 OK\n" +
                          JSON.stringify({ summary: "…" })}
                      </pre>
                    </CollapsibleContent>
                  </Collapsible>
                )}
              </>
            )}
            <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
              <Button
                variant="outline"
                type="button"
                disabled={blocked}
                onClick={(e) => {
                  if (e.currentTarget.form?.reportValidity()) setPreview(true);
                }}
              >
                <FlaskConical />
                {t("aiSummaryPreview")}
              </Button>
              <Button type="submit" disabled={blocked}>
                {busy ? <Spinner /> : <Save />}
                {t("save")}
              </Button>
            </div>
          </FieldGroup>
        </FieldSet>
      </form>
      {preview && (
        <Preview
          api={api}
          settings={active}
          text={t}
          close={() => setPreview(false)}
        />
      )}
    </AdminPage>
  );
}
