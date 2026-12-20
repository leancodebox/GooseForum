import { ArrowRight, RotateCcw, Save } from "lucide-react";
import type { AISettings, GooseAdminApi } from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Switch } from "@gooseforum/ui/components/switch";
import { Textarea } from "@gooseforum/ui/components/textarea";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { AdminPage } from "../components/admin-page";
import type { AdminTextKey } from "../i18n";
import { Choice, modelOptions, useAISettings } from "./ai-settings";

export default function AIAppsPage({
  api,
  text: t,
}: {
  api: GooseAdminApi;
  text: (key: AdminTextKey) => string;
}) {
  const { data, setData, busy, loading, save } = useAISettings(api, t);
  if (!data?.summary) return loading ? <Spinner /> : <p>{t("loadFailed")}</p>;
  const s = data.summary;
  const update = (change: Partial<AISettings["summary"]>) =>
    setData({ ...data, summary: { ...s, ...change } });
  const options = modelOptions(data);
  const modelKey = (ref: AISettings["defaultModel"]) =>
    ref ? ref.providerId + "|" + ref.modelId : "-";
  const current = options[modelKey(data.defaultModel)];
  return (
    <AdminPage spacing="relaxed">
      <h2 className="text-lg font-semibold">{t("aiApps")}</h2>
      <form
        className="max-w-3xl"
        onSubmit={(e) => {
          e.preventDefault();
          if (!s.prompt.trim() || s.minLength > s.maxInput) {
            toast.error(t("aiSummaryInvalid"));
            return;
          }
          void save(data);
        }}
      >
        <fieldset disabled={busy} className="min-w-0">
          <FieldGroup>
            <Field orientation="horizontal" className="border-b pb-5">
              <FieldContent>
                <FieldLabel htmlFor="summary-enabled">
                  {t("aiSummary")}
                </FieldLabel>
                <FieldDescription>{t("aiSummaryScope")}</FieldDescription>
                {!data.enabled && (
                  <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                    {t("aiInactive")}
                    <a
                      href="/admin/ai/providers"
                      className="inline-flex items-center gap-1 font-medium text-foreground hover:underline"
                    >
                      {t("aiServices")}
                      <ArrowRight className="size-4" />
                    </a>
                  </div>
                )}
              </FieldContent>
              <Switch
                id="summary-enabled"
                checked={s.enabled}
                disabled={!data.enabled && !s.enabled}
                onCheckedChange={(enabled) => update({ enabled })}
              />
            </Field>
            <Field>
              <FieldLabel>{t("aiSummaryModel")}</FieldLabel>
              <Choice
                label={t("aiSummaryModel")}
                value={modelKey(s.model)}
                options={{
                  "-": t("aiFollowDefault") + (current ? " · " + current : ""),
                  ...options,
                }}
                onChange={(v) => {
                  if (!v) return;
                  const [providerId, modelId] = v.split("|");
                  update({ model: v === "-" ? null : { providerId, modelId } });
                }}
              />
            </Field>
            <div className="grid gap-5 sm:grid-cols-3">
              {(
                [
                  ["minLength", "aiMinLength", 64000],
                  ["targetLength", "aiTargetLength", 255],
                  ["maxInput", "aiMaxInput", 64000],
                ] as const
              ).map(([name, label, max]) => (
                <Field key={name}>
                  <FieldLabel htmlFor={name}>{t(label)}</FieldLabel>
                  <Input
                    id={name}
                    type="number"
                    required
                    min={1}
                    max={max}
                    value={s[name] || ""}
                    onChange={(e) => update({ [name]: Number(e.target.value) })}
                  />
                </Field>
              ))}
            </div>
            <Field>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <FieldLabel htmlFor="summary-prompt">
                  {t("aiPrompt")}
                </FieldLabel>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={s.prompt === data.defaultSummaryPrompt}
                  onClick={() => update({ prompt: data.defaultSummaryPrompt })}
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
            <div className="flex justify-end">
              <Button type="submit">
                {busy ? <Spinner /> : <Save />}
                {t("save")}
              </Button>
            </div>
          </FieldGroup>
        </fieldset>
      </form>
    </AdminPage>
  );
}
