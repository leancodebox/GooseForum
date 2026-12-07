import { useAdminPageLoadError } from '../page-ready'
import { errorMessage } from "../error-message";
import { AdminPage } from '../components/admin-page'
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type {
  GooseAdminApi,
  SensitiveWord,
  SensitiveWordSettings,
} from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import {
  Field,
  FieldDescription,
  FieldLabel,
} from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@gooseforum/ui/components/select";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { Switch } from "@gooseforum/ui/components/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@gooseforum/ui/components/table";
import { Pencil, Plus, RefreshCw, Save, Search, Trash2, X } from "lucide-react";
import { toast } from "@gooseforum/ui/components/sonner";
import type { ModerationSettingsTextKey } from "../moderation-settings-i18n";
type Text = (k: ModerationSettingsTextKey) => string;
const blank = (): SensitiveWord => ({
  id: 0,
  word: "",
  action: "reject",
  replacement: "",
  enabled: true,
});
export function SensitiveWordsSettingsPage({
  api,
  text,
}: {
  api: GooseAdminApi;
  text: Text;
}) {
  const [settings, setSettings] = useState<SensitiveWordSettings>({
    enabled: false,
    mode: "after_review",
  });
  const [clearToken, setClearToken] = useState(false);
  const [editingToken, setEditingToken] = useState(false);
  const [savedURL, setSavedURL] = useState("");
  const method = settings.provider === "external" ? "external" : settings.enabled ? "local" : "off";
  const urlChanged = (settings.url ?? "") !== savedURL;
  const keepToken = settings.hasToken && !clearToken && !urlChanged;
  const [words, setWords] = useState<SensitiveWord[]>([]);
  const [editor, setEditor] = useState(blank);
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [settingsLoaded, setSettingsLoaded] = useState(false);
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
      const a = await api.settings.sensitiveWordSettings();
      setSettings(a);
      setSavedURL(a.url ?? "");
      setEditingToken(false);
      setClearToken(false);
      setSettingsLoaded(true);
    } catch (r) {
      reportLoadError(errorMessage(r, tr.current("loadFailed")));
    } finally {
      setLoading(false);
    }
  }, [reportLoadError, api]);
  useEffect(() => {
    void load();
  }, [load]);
  useEffect(() => {
    if (!settingsLoaded || method !== "local") return;
    let active = true;
    api.settings.sensitiveWords().then(
      (items) => { if (active) setWords(items); },
      (err) => { if (active) toast.error(errorMessage(err, tr.current("loadFailed"))); },
    );
    return () => { active = false; };
  }, [api, method, settingsLoaded]);
  const filtered = useMemo(
    () =>
      words.filter((x) => `${x.word} ${x.replacement}`.includes(search.trim())),
    [search, words],
  );
  const visible = filtered.slice((page - 1) * 50, page * 50);
  async function saveSettings() {
    setSaving(true);
    try {
      await api.settings.saveSensitiveWordSettings(settings, clearToken);
      const saved = await api.settings.sensitiveWordSettings();
      setSettings(saved);
      setSavedURL(saved.url ?? "");
      setEditingToken(false);
      setClearToken(false);
      toast.success(text("saved"));
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }
  async function saveWord() {
    if (!editor.word.trim()) return;
    setSaving(true);
    try {
      const saved = await api.settings.saveSensitiveWord({
        ...editor,
        word: editor.word.trim(),
      });
      setWords((current) => {
        const i = current.findIndex((x) => x.id === saved.id);
        return i < 0
          ? [...current, saved]
          : current.map((x) => (x.id === saved.id ? saved : x));
      });
      setEditor(blank());
      toast.success(text("saved"));
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }
  async function toggle(word: SensitiveWord, enabled: boolean) {
    setSaving(true);
    try {
      const saved = await api.settings.saveSensitiveWord({ ...word, enabled });
      setWords(words.map((x) => (x.id === saved.id ? saved : x)));
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }
  async function remove(id: number) {
    setSaving(true);
    try {
      await api.settings.deleteSensitiveWord(id);
      setWords(words.filter((x) => x.id !== id));
      if (editor.id === id) setEditor(blank());
    } catch (r) {
      toast.error(errorMessage(r, text("saveFailed")));
    } finally {
      setSaving(false);
    }
  }
  return (
    <AdminPage spacing="relaxed">
      <header className="flex items-center justify-between">
        <div>
          <h2 className="text-lg font-semibold">{text("sensitive")}</h2>

        </div>
        <Button
          size="sm"
          disabled={!settingsLoaded || loading || saving}
          onClick={() => void saveSettings()}
        >
          <Save data-icon="inline-start" />
          {text("save")}
        </Button>
      </header>
      <fieldset disabled={!settingsLoaded || loading || saving} className="min-w-0 space-y-5 rounded-lg border p-4">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field>
            <FieldLabel htmlFor="detector-method">{text("method")}</FieldLabel>
            <Select value={method} disabled={!settingsLoaded || loading || saving} onValueChange={(value) => {
              setSettings({ ...settings, provider: value === "external" ? "external" : "local", enabled: value !== "off" });
            }}>
              <SelectTrigger id="detector-method" className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {(["off", "local", "external"] as const).map((value) => (
                    <SelectItem key={value} value={value}>{text(value)}</SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          {method !== "off" && (
            <Field>
              <FieldLabel htmlFor="publish-timing">{text("publishWhen")}</FieldLabel>
              <Select value={settings.mode} disabled={!settingsLoaded || loading || saving} onValueChange={(mode) =>
                setSettings({ ...settings, mode: mode as SensitiveWordSettings["mode"] })}>
                <SelectTrigger id="publish-timing" className="w-full"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectItem value="after_review">{text("afterReview")}</SelectItem>
                    <SelectItem value="visible_then_review">{text("visibleThenReview")}</SelectItem>
                  </SelectGroup>
                </SelectContent>
              </Select>
            </Field>
          )}
        </div>
        {method === "external" && (
          <div className="space-y-4 border-t pt-4">
            <Field>
              <FieldLabel htmlFor="detector-url">{text("url")}</FieldLabel>
              <Input id="detector-url" type="url" value={settings.url ?? ""}
                onChange={(e) => setSettings({ ...settings, url: e.target.value })} />
              <FieldDescription>{text("summary")}</FieldDescription>
            </Field>
            <details className="min-w-0 rounded-md border px-3 py-2 text-sm">
              <summary className="cursor-pointer font-medium">{text("protocol")}</summary>
              <div className="mt-3 space-y-3">
                <pre className="overflow-x-auto rounded bg-muted p-3">{`POST  ·  Content-Type: application/json

[
  {"key": "summary", "text": "Hello"},
  {"key": "signature", "text": "..."}
]`}</pre>
                <pre className="overflow-x-auto rounded bg-muted p-3">{`HTTP 200

[
  {"key": "signature", "decision": "sensitive", "reason": "..."},
  {"key": "summary", "decision": "pass"}
]`}</pre>
                <p>{text("rules")}</p>
                <p>{text("optionalToken")} · <code>Authorization: Bearer &lt;token&gt;</code></p>
              </div>
            </details>
            <Field>
              <FieldLabel htmlFor="detector-token">{text("optionalToken")}</FieldLabel>
              {keepToken && !editingToken ? (
                <div className="flex flex-wrap items-center gap-2">
                  <span>{text("configured")}</span>
                  <Button size="sm" variant="outline" onClick={() => setEditingToken(true)}>{text("changeToken")}</Button>
                  <Button size="sm" variant="ghost" onClick={() => setClearToken(true)}>{text("remove")}</Button>
                </div>
              ) : (
                <Input id="detector-token" type="password" autoComplete="new-password"
                  value={settings.token ?? ""} onChange={(e) => setSettings({ ...settings, token: e.target.value })} />
              )}
              {urlChanged && settings.hasToken && <FieldDescription>{text("tokenHint")}</FieldDescription>}
            </Field>
          </div>
        )}
      </fieldset>
      {method === "local" && <section className="overflow-hidden rounded-lg border">
        <div className="flex flex-col gap-2 border-b bg-muted/20 p-2 md:flex-row md:items-center md:justify-between">
          <div className="flex items-center gap-3">
            <span className="font-medium">
              {text("dictionary")} {filtered.length}
            </span>
            <div className="relative">
              <Search className="absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(1);
                }}
                className="h-8 pl-8"
                placeholder={text("search")}
              />
            </div>
          </div>
          <div className="flex items-center gap-1">
            <Button
              variant="outline"
              size="sm"
              disabled={!settingsLoaded || loading || saving}
              onClick={async () => {
                try { setWords(await api.settings.sensitiveWords()); }
                catch (err) { toast.error(errorMessage(err, text("loadFailed"))); }
              }}
            >
              <RefreshCw data-icon="inline-start" />
              {text("refresh")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={page <= 1}
              onClick={() => setPage(page - 1)}
            >
              {text("previous")}
            </Button>
            <span>{page}</span>
            <Button
              variant="outline"
              size="sm"
              disabled={page * 50 >= filtered.length}
              onClick={() => setPage(page + 1)}
            >
              {text("next")}
            </Button>
          </div>
        </div>
        <div className="grid items-end gap-2 border-b p-3 md:grid-cols-[minmax(0,2fr)_140px_minmax(0,2fr)_auto]">
          <F
            label={text("word")}
            value={editor.word}
            onChange={(word) => setEditor({ ...editor, word })}
          />
          <Field>
            <FieldLabel>{text("action")}</FieldLabel>
            <Select
              value={editor.action}
              onValueChange={(action) =>
                setEditor({
                  ...editor,
                  action: action as SensitiveWord["action"],
                })
              }
            >
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  <SelectItem value="reject">{text("reject")}</SelectItem>
                  <SelectItem value="replace">{text("replace")}</SelectItem>
                  <SelectItem value="record">{text("record")}</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>
          </Field>
          <F
            label={text("replacement")}
            value={editor.replacement}
            disabled={editor.action !== "replace"}
            onChange={(replacement) => setEditor({ ...editor, replacement })}
          />
          <div className="flex gap-1">
            <Button
              disabled={saving || !editor.word.trim()}
              onClick={() => void saveWord()}
            >
              {editor.id ? (
                <Save data-icon="inline-start" />
              ) : (
                <Plus data-icon="inline-start" />
              )}
              {editor.id ? text("edit") : text("add")}
            </Button>
            {editor.id ? (
              <Button variant="ghost" onClick={() => setEditor(blank())}>
                <X />
              </Button>
            ) : null}
          </div>
        </div>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{text("word")}</TableHead>
              <TableHead className="w-28">{text("action")}</TableHead>
              <TableHead>{text("replacement")}</TableHead>
              <TableHead className="w-20">{text("enabled")}</TableHead>
              <TableHead className="w-20" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {loading ? (
              <TableRow>
                <TableCell colSpan={5} className="h-24 text-center">
                  <Spinner />
                </TableCell>
              </TableRow>
            ) : visible.length ? (
              visible.map((word) => (
                <TableRow key={word.id}>
                  <TableCell className="break-all font-medium">
                    {word.word}
                  </TableCell>
                  <TableCell>{text(word.action)}</TableCell>
                  <TableCell className="break-all font-mono text-sm">
                    {word.action === "replace" ? word.replacement || "—" : "—"}
                  </TableCell>
                  <TableCell>
                    <Switch
                      checked={word.enabled}
                      disabled={saving}
                      onCheckedChange={(v) => void toggle(word, v)}
                    />
                  </TableCell>
                  <TableCell>
                    <div className="flex">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        onClick={() => setEditor({ ...word })}
                      >
                        <Pencil />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        onClick={() => void remove(word.id)}
                      >
                        <Trash2 />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))
            ) : (
              <TableRow>
                <TableCell
                  colSpan={5}
                  className="h-24 text-center text-muted-foreground"
                >
                  {text("empty")}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </section>}
    </AdminPage>
  );
}
function F({
  label,
  value,
  onChange,
  disabled = false,
}: {
  label: string;
  value: string;
  onChange(v: string): void;
  disabled?: boolean;
}) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <Input
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}
