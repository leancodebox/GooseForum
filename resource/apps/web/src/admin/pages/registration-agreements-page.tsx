import { useEffect, useState } from "react";
import type { AgreementDocument, AgreementTranslations, GooseAdminApi } from "@gooseforum/client";
import { localeMenuOrder, localeLabels } from "@gooseforum/client/i18n/locale";
import { Field, FieldLabel } from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Button } from "@gooseforum/ui/components/button";
import { toast } from "@gooseforum/ui/components/sonner";
import { AdminPage } from "../components/admin-page";
import { AnnouncementMarkdownEditor } from "../components/announcement-markdown-editor";
import { useAdminPageReady } from "../page-ready";
import { errorMessage } from "../error-message";
import type { SettingsText } from "../settings-i18n";
import type { ContentSettingsTextKey } from "../content-settings-i18n";

interface Props {
  api: GooseAdminApi;
  title: string;
  text: SettingsText;
  editorText: (key: ContentSettingsTextKey) => string;
}

export function RegistrationAgreementsPage({ api, title, text, editorText }: Props) {
  const [translations, setTranslations] = useState<AgreementTranslations>({});
  const [locale, setLocale] = useState("zh");
  const [kind, setKind] = useState<"terms" | "privacy">("terms");
  const [saving, setSaving] = useState(false);
  const [editorBusy, setEditorBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const error = loadError === null ? "" : loadError || text("loadFailed");
  useAdminPageReady(loading, error);

  useEffect(() => {
    let active = true;
    async function load() {
      try {
        const result = await api.settings.agreements();
        if (active) {
          setLoadError(null);
          setTranslations(result.agreements);
          setLocale(result.defaultLocale);
        }
      } catch (reason) {
        if (active) setLoadError(errorMessage(reason, ""));
      } finally {
        if (active) setLoading(false);
      }
    }
    void load();
    return () => { active = false; };
  }, [api]);

  const pair = translations[locale];
  const document = pair?.[kind];
  const busy = saving || editorBusy;

  function editAgreement(change: Partial<AgreementDocument>) {
    setTranslations(current => {
      const selected = current[locale];
      return {
        ...current,
        [locale]: { ...selected, [kind]: { ...selected[kind], ...change } },
      };
    });
  }

  async function save() {
    if (!document || busy) return;
    setSaving(true);
    try {
      await api.settings.saveAgreement(locale, kind, document);
      toast.success(text("saved"));
    } catch (reason) {
      toast.error(errorMessage(reason, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }

  return (
    <AdminPage>
      <header className="flex items-center justify-between gap-4">
        <h2 className="text-lg font-semibold">{title}</h2>
        <Button disabled={!document || busy} onClick={() => void save()}>{text("save")}</Button>
      </header>
      {error && <p role="alert">{error}</p>}
      {pair && document && (
        <section className="flex min-w-0 flex-col gap-5">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="flex flex-wrap gap-2">
              {(["terms", "privacy"] as const).map(value => (
                <Button key={value} aria-pressed={kind === value} variant={kind === value ? "default" : "outline"}
                  disabled={busy} onClick={() => setKind(value)}>
                  {pair[value].title || "/" + value}
                </Button>
              ))}
            </div>
            <label className="flex items-center gap-2 text-sm">
              {text("agreementLanguage")}
              <select className="rounded-md border bg-background px-2 py-1.5" disabled={busy} value={locale} onChange={event => setLocale(event.target.value)}>
                {localeMenuOrder.map(language => <option key={language} value={language}>{localeLabels[language].label}</option>)}
              </select>
            </label>
          </div>
          <Field>
            <FieldLabel htmlFor="agreement-title">{text("agreementTitle")}</FieldLabel>
            <Input id="agreement-title" disabled={busy} value={document.title} onChange={event => editAgreement({ title: event.target.value })} />
          </Field>
          <AnnouncementMarkdownEditor key={locale + kind} value={document.body} disabled={saving} text={editorText}
            onChange={body => editAgreement({ body })} renderPreview={api.settings.previewAgreement} onBusyChange={setEditorBusy}
            onUploadImage={async file => {
              const result = await api.pages.uploadImage(file);
              if (!result.url) throw new Error(editorText("announcementEditorUploadFailed"));
              return result.url;
            }}
          />
        </section>
      )}
    </AdminPage>
  );
}
