import { AdminPage, AdminPageHeader } from '../components/admin-page'
import { useAdminPageLoadError } from '../page-ready'
import { OneboxSettings, validLimits } from "./onebox-settings";
import { errorMessage } from "../error-message";
import { useCallback, useEffect, useRef, useState } from "react";
import type { GooseAdminApi, PostingSettings } from "@gooseforum/client";
import { Badge } from "@gooseforum/ui/components/badge";
import { Button } from "@gooseforum/ui/components/button";
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { Switch } from "@gooseforum/ui/components/switch";
import { FileText, Plus, Save, Trash2, Upload } from "lucide-react";
import { toast } from "@gooseforum/ui/components/sonner";
import type { ContentSettingsTextKey } from "../content-settings-i18n";
type Text = (k: ContentSettingsTextKey) => string;
const attachmentDefaults = { enabled: true, maxFileSizeKb: 5120, maxFilesPerPost: 5, extensions: [".pdf", ".txt", ".zip"] };
const oneboxDefaults = { enabled: false, allowAll: false, domains: [], blockedDomains: [], cards: true, inlineTitles: true, maxPerPost: 5 };
const defaults: PostingSettings = {
  discussion: { allowAuthorClose: false },
  attachments: attachmentDefaults,
  externalLinks: { enabled: false, whitelist: [] },
  onebox: oneboxDefaults,
  textControl: {
    minPostLength: 5,
    maxPostLength: 50000,
    minTitleLength: 5,
    maxTitleLength: 100,
  },
  uploadControl: {
    allowAttachments: true,
    authorizedExtensions: [".jpg", ".jpeg", ".png", ".gif", ".webp"],
    maxAttachmentSizeKb: 5120,
  },
};
function DomainList({
  label, domains, disabled, onChange, text, hint,
}: {
  label: string;
  domains: string[];
  disabled: boolean;
  onChange: (domains: string[]) => void;
  text: Text;
  hint?: string;
}) {
  return (
    <Field aria-label={label}>
      <FieldLabel>{label}</FieldLabel>
      {domains.map((domain, index) => (
        <div key={index} className="flex items-center gap-2">
          <Input
            aria-label={`${label} ${index + 1}`}
            placeholder="example.com"
            autoCapitalize="none"
            spellCheck={false}
            disabled={disabled}
            value={domain}
            onChange={event => {
              const next = [...domains];
              next[index] = event.target.value;
              onChange(next);
            }}
          />
          <Button
            type="button" variant="ghost" size="icon" disabled={disabled}
            aria-label={`${text("remove")} ${index + 1}`}
            title={text("remove")}
            onClick={() => onChange(domains.filter((_, i) => i !== index))}
          >
            <Trash2 />
          </Button>
        </div>
      ))}
      <Button type="button" variant="outline" className="w-fit" disabled={disabled}
        onClick={() => onChange([...domains, ""])}>
        <Plus data-icon="inline-start" />
        {text("add")}
      </Button>
      {hint && <FieldDescription>{hint}</FieldDescription>}
    </Field>
  );
}

export function PostingSettingsPage({
  api,
  text,
}: {
  api: GooseAdminApi;
  text: Text;
}) {
  const [form, setForm] = useState(defaults);
  const [revision, setRevision] = useState(0);
  const [extension, setExtension] = useState("");
  const [loading, setLoading] = useState(true);
  const reportLoadError = useAdminPageLoadError(loading, toast.error)
  const [saving, setSaving] = useState(false);
  const tr = useRef(text);
  useEffect(() => {
    tr.current = text;
  }, [text]);
  const load = useCallback(async () => {
    setLoading(true);
    try {
      const v = await api.settings.posting();
      setForm({
        discussion: { allowAuthorClose: v.discussion?.allowAuthorClose ?? false },
        attachments: { ...attachmentDefaults, ...v.attachments },
        onebox: { ...oneboxDefaults, ...v.onebox, domains: v.onebox?.domains ?? [], blockedDomains: v.onebox?.blockedDomains ?? [] },
        externalLinks: {
          enabled: v.externalLinks?.enabled ?? false,
          whitelist: v.externalLinks?.whitelist ?? [],
        },
        textControl: { ...defaults.textControl, ...v.textControl },
        uploadControl: {
          ...defaults.uploadControl,
          ...v.uploadControl,
          authorizedExtensions: Array.isArray(
            v.uploadControl?.authorizedExtensions,
          )
            ? v.uploadControl.authorizedExtensions
            : defaults.uploadControl.authorizedExtensions,
        },
      });
    } catch (r) {
      reportLoadError(errorMessage(r, tr.current("loadFailed")));
    } finally {
      setLoading(false);
    }
  }, [reportLoadError, api]);
  useEffect(() => {
    void load();
  }, [load]);
  function number(
    section: "textControl" | "uploadControl",
    key: string,
    value: number,
  ) {
    setForm((current) => ({
      ...current,
      [section]: { ...current[section], [key]: value },
    }));
  }
  function updateOnebox(change: Partial<NonNullable<PostingSettings["onebox"]>>) {
    setForm(current => ({ ...current, onebox: { ...oneboxDefaults, ...current.onebox, ...change } }));
  }
  function add() {
    const v = extension.trim().toLowerCase();
    if (!v) return;
    if (!v.startsWith(".")) {
      toast.warning(text("invalidExtension"));
      return;
    }
    if (!form.uploadControl.authorizedExtensions.includes(v))
      setForm({
        ...form,
        uploadControl: {
          ...form.uploadControl,
          authorizedExtensions: [...form.uploadControl.authorizedExtensions, v],
        },
      });
    setExtension("");
  }
  async function save() {
    const extensions = (form.attachments?.extensions ?? []).map(value => value.trim().toLowerCase());
    if (extensions.some(value => !attachmentDefaults.extensions.includes(value)) || new Set(extensions).size !== extensions.length) {
      toast.warning(text("attachmentTypesInvalid"));
      return;
    }
    setSaving(true);
    try {
      await api.settings.savePosting({ ...form, attachments: { ...attachmentDefaults, ...form.attachments, extensions } });
      setRevision(v => v + 1);
      toast.success(text("saved"));
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }
  return (
    <AdminPage spacing="relaxed">
      <AdminPageHeader title={text("posting")}>
        <Button
          size="sm"
          disabled={loading || saving || !validLimits(form.onebox?.limits)}
          onClick={() => void save()}
        >
          {saving ? (
            <Spinner data-icon="inline-start" />
          ) : (
            <Save data-icon="inline-start" />
          )}
          {text("save")}
        </Button>
      </AdminPageHeader>

      <div className="grid items-start gap-10 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-8">
          <FieldSet>
            <FieldLegend className="flex items-center gap-2 border-b pb-2">
              <FileText className="size-5 text-muted-foreground" />
              {text("text")}
            </FieldLegend>
            <div className="grid gap-5 sm:grid-cols-2">
              <N
                label={text("minTitle")}
                value={form.textControl.minTitleLength}
                disabled={loading}
                onChange={(v) => number("textControl", "minTitleLength", v)}
              />
              <N
                label={text("maxTitle")}
                value={form.textControl.maxTitleLength}
                disabled={loading}
                onChange={(v) => number("textControl", "maxTitleLength", v)}
              />
              <N
                label={text("minPost")}
                value={form.textControl.minPostLength}
                disabled={loading}
                onChange={(v) => number("textControl", "minPostLength", v)}
              />
              <N
                label={text("maxPost")}
                value={form.textControl.maxPostLength}
                disabled={loading}
                onChange={(v) => number("textControl", "maxPostLength", v)}
              />


            </div>
          </FieldSet>
          <Field orientation="horizontal">
            <FieldLabel htmlFor="allow-author-close">{text("allowAuthorClose")}</FieldLabel>
            <Switch id="allow-author-close" checked={form.discussion?.allowAuthorClose ?? false}
              disabled={loading || saving}
              onCheckedChange={(allowAuthorClose) => setForm(current => ({ ...current, discussion: { allowAuthorClose } }))} />
          </Field>
          <FieldSet>
            <FieldLegend>{text("externalLinks")}</FieldLegend>
            <FieldGroup>
              <Field orientation="horizontal">
                <FieldLabel htmlFor="external-links-enabled">
                  {text("externalLinksEnabled")}
                </FieldLabel>
                <Switch
                  id="external-links-enabled"
                  disabled={loading || saving}
                  checked={form.externalLinks?.enabled ?? false}
                  onCheckedChange={(enabled) => setForm(current => ({
                    ...current,
                    externalLinks: { enabled, whitelist: current.externalLinks?.whitelist ?? [] },
                  }))}
                />
              </Field>
              <FieldDescription>{text("externalLinksHint")}</FieldDescription>
              <DomainList
                text={text}
                label={text("externalLinksWhitelist")}
                hint={text("externalLinksWhitelistHint")}
                domains={form.externalLinks?.whitelist ?? []}
                disabled={loading || saving}
                onChange={whitelist => setForm(current => ({
                  ...current, externalLinks: { enabled: current.externalLinks?.enabled ?? false, whitelist },
                }))}
              />
              <Field orientation="horizontal">
                <FieldLabel htmlFor="onebox-enabled">{text("onebox")}</FieldLabel>
                <Switch id="onebox-enabled" disabled={loading || saving}
                  checked={form.onebox?.enabled ?? false} onCheckedChange={enabled => updateOnebox({ enabled })} />
              </Field>
              {([["cards", "oneboxCards"], ["inlineTitles", "oneboxInlineTitles"], ["allowAll", "oneboxAllowAll"]] as const).map(([key, label]) => (
                <Field orientation="horizontal" key={key}>
                  <FieldLabel htmlFor={`onebox-${key}`}>{text(label)}</FieldLabel>
                  <Switch id={`onebox-${key}`} disabled={loading || saving || !form.onebox?.enabled}
                    checked={form.onebox?.[key] ?? oneboxDefaults[key]} onCheckedChange={checked => updateOnebox({ [key]: checked })} />
                </Field>
              ))}
              <Field orientation="horizontal">
                <FieldLabel htmlFor="onebox-max">{text("oneboxMax")}</FieldLabel>
                <Input id="onebox-max" type="number" min={1} max={10} className="w-20"
                  disabled={loading || saving || !form.onebox?.enabled}
                  value={form.onebox?.maxPerPost || ""}
                  onChange={event => updateOnebox({ maxPerPost: Number(event.target.value) })}
                  onBlur={() => updateOnebox({ maxPerPost: Math.min(10, Math.max(1, Math.trunc(form.onebox?.maxPerPost || 5))) })} />
              </Field>
              {!form.onebox?.allowAll && (
                <DomainList text={text} label={text("oneboxDomains")}
                  domains={form.onebox?.domains ?? []} disabled={loading || saving}
                  onChange={domains => updateOnebox({ domains })} />
              )}
              <DomainList text={text} label={text("oneboxBlocked")}
                domains={form.onebox?.blockedDomains ?? []} disabled={loading || saving}
                onChange={blockedDomains => updateOnebox({ blockedDomains })} />
              <OneboxSettings api={api} text={text} revision={revision} disabled={loading || saving}
                limits={form.onebox?.limits} onChange={limits => updateOnebox({ limits })} />
            </FieldGroup>
          </FieldSet>
        </div>
        <FieldSet>
          <FieldLegend className="flex items-center gap-2 border-b pb-2">
            <Upload className="size-5 text-muted-foreground" />
            {text("uploads")}
          </FieldLegend>
          <FieldGroup>
            <Field
              orientation="horizontal"
              className="rounded-lg border bg-muted/10 p-4"
            >
              <div className="flex-1">
                <FieldLabel>{text("allowAttachments")}</FieldLabel>
                <FieldDescription>{text("allowHint")}</FieldDescription>
              </div>
              <Switch
                checked={form.uploadControl.allowAttachments}
                onCheckedChange={(allowAttachments) =>
                  setForm({
                    ...form,
                    uploadControl: { ...form.uploadControl, allowAttachments },
                  })
                }
              />
            </Field>
            <div className="grid gap-5 sm:grid-cols-2">

              <N
                label={text("maxSize")}
                value={form.uploadControl.maxAttachmentSizeKb}
                disabled={!form.uploadControl.allowAttachments}
                onChange={(v) =>
                  number("uploadControl", "maxAttachmentSizeKb", v)
                }
              />

            </div>
            <Field>
              <FieldLabel>{text("extensions")}</FieldLabel>
              <div className="flex gap-2">
                <Input
                  value={extension}
                  onChange={(e) => setExtension(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      add();
                    }
                  }}
                  placeholder={text("extensionPlaceholder")}
                />
                <Button variant="secondary" onClick={add}>
                  <Plus data-icon="inline-start" />
                  {text("add")}
                </Button>
              </div>
              <div className="flex flex-wrap gap-2">
                {form.uploadControl.authorizedExtensions.map((v) => (
                  <Badge key={v} variant="secondary" className="gap-2">
                    {v}
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      onClick={() =>
                        setForm({
                          ...form,
                          uploadControl: {
                            ...form.uploadControl,
                            authorizedExtensions:
                              form.uploadControl.authorizedExtensions.filter(
                                (x) => x !== v,
                              ),
                          },
                        })
                      }
                    >
                      <Trash2 />
                    </Button>
                  </Badge>
                ))}
              </div>
            </Field>
          </FieldGroup>
        </FieldSet>
      </div>
      <FieldSet>
        <FieldLegend>{text("attachmentSettings")}</FieldLegend>
        <FieldDescription>{text("attachmentStorage")}</FieldDescription>
        <Field orientation="horizontal"><FieldLabel>{text("attachmentEnabled")}</FieldLabel><Switch aria-label={text("attachmentEnabled")} checked={form.attachments?.enabled ?? false} disabled={loading || saving} onCheckedChange={(enabled) => setForm({ ...form, attachments: { ...attachmentDefaults, ...form.attachments, enabled } })} /></Field>
        <div className="grid gap-4 sm:grid-cols-2">
          {(["maxFileSizeKb", "maxFilesPerPost"] as const).map((key, index) => <N key={key} label={text((["attachmentSize", "attachmentCount"] as const)[index])} value={(form.attachments || attachmentDefaults)[key]} disabled={loading || saving} onChange={(value) => setForm({ ...form, attachments: { ...attachmentDefaults, ...form.attachments, [key]: value } })} />)}
        </div>
        <Field>
          <FieldLabel>{text("attachmentTypes")}</FieldLabel>
          <div className="space-y-2">
            {(form.attachments?.extensions ?? []).map((value, index) => <div key={index} className="flex items-center gap-2">
              <Input aria-label={`${text("attachmentTypes")} ${index + 1}`} value={value} disabled={loading || saving} onChange={event => setForm(current => ({ ...current, attachments: { ...attachmentDefaults, ...current.attachments, extensions: (current.attachments?.extensions ?? []).map((item, i) => i === index ? event.target.value : item) } }))} />
              <Button type="button" variant="ghost" size="icon" aria-label={`${text("remove")} ${value || index + 1}`} title={text("remove")} disabled={loading || saving} onClick={() => setForm(current => ({ ...current, attachments: { ...attachmentDefaults, ...current.attachments, extensions: (current.attachments?.extensions ?? []).filter((_, i) => i !== index) } }))}><Trash2 /></Button>
            </div>)}
            <Button type="button" variant="outline" size="sm" disabled={loading || saving} onClick={() => setForm(current => ({ ...current, attachments: { ...attachmentDefaults, ...current.attachments, extensions: [...(current.attachments?.extensions ?? []), ""] } }))}><Plus />{text("add")}</Button>
          </div>
        </Field>
      </FieldSet>

    </AdminPage>
  );
}
function N({
  label,
  value,
  onChange,
  disabled,
}: {
  label: string;
  value: number;
  onChange(v: number): void;
  disabled: boolean;
}) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <Input
        type="number"
        aria-label={label}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(Number(e.target.value))}
      />
    </Field>
  );
}
