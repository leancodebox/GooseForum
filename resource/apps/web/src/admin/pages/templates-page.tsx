import { useEffect, useState } from 'react'
import type { GooseAdminApi } from '@gooseforum/client'
import { localeLabels, localeMenuOrder, type Locale } from '@gooseforum/client/i18n/locale'
import { adminText } from '@gooseforum/i18n/admin'
import { Button } from '@gooseforum/ui/components/button'
import { Textarea } from '@gooseforum/ui/components/textarea'
import { Popover, PopoverContent, PopoverTrigger } from '@gooseforum/ui/components/popover'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { toast } from '@gooseforum/ui/components/sonner'
import { AdminPage } from '../components/admin-page'
import { useAdminPageReady } from '../page-ready'
import { errorMessage } from '../error-message'

type Entry = Awaited<ReturnType<GooseAdminApi['settings']['templates']>>[number]
type Props = {api: GooseAdminApi; locale: Locale}

const previewPolicy = `<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:">`

function download(name: string, source: string) {
  const url = URL.createObjectURL(new Blob([source], {type: 'text/html;charset=utf-8'}))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export function TemplatesPage({api, locale}: Props) {
  const [entries, setEntries] = useState<Entry[]>([])
  const [selected, select] = useState('')
  const [error, setError] = useState('')
  const [edits, setEdits] = useState<Record<string, string>>({})
  const shell = adminText(locale, 'admin.shell')
  useEffect(() => {
    let active = true
    api.settings.templates(locale).then(rows => {
      if (active) {setEntries(rows); setError('')}
    }).catch(err => {if (active) setError(String(err))})
    return () => {active = false}
  }, [api, locale])
  useAdminPageReady(!entries.length && !error, error)
  const entry = entries.find(item => item.id === selected) ?? entries[0]
  return <AdminPage spacing="relaxed">
    <h1 className="text-xl font-semibold">{shell('templateManagement')}</h1>
    {error && <p role="alert">{error}</p>}
    <nav className="flex flex-wrap items-center gap-2">{Array.from(new Set(entries.map(item => item.group))).map(group =>
      <div key={group} className="flex flex-wrap items-center gap-1">
        <span className="mr-2 text-sm text-muted-foreground">{group === 'email' ? shell('mail') : group}</span>
        {entries.filter(item => item.group === group).map(item =>
          <Button key={item.id} size="sm" aria-pressed={item.id === entry?.id} variant={item.id === entry?.id ? 'secondary' : 'ghost'} onClick={() => select(item.id)}>{item.name}</Button>)}
      </div>)}</nav>
    {entry && <TemplateDetail key={entry.id + ':' + entry.revision} api={api} locale={locale} entry={entry}
      source={edits[entry.id + ':' + entry.revision] ?? (entry.body || entry.default)}
      edit={value => setEdits(previous => ({...previous, [entry.id + ':' + entry.revision]: value}))}
      onSaved={saved => setEntries(rows => rows.map(row => row.id === entry.id ? {...row, ...saved} : row))} />}
  </AdminPage>
}

function TemplateDetail({api, locale, entry, source, edit, onSaved}: Props & {entry: Entry; source: string; edit: (value: string) => void; onSaved: (saved: Pick<Entry, 'body' | 'revision' | 'updatedAt'>) => void}) {
  const text = adminText(locale, 'admin.settings')
  const previewLabel = adminText(locale, 'admin.content-settings')('announcementEditorPreview')
  const [lang, setLang] = useState(locale)
  const [preview, setPreview] = useState<{source: string; lang: Locale; html?: string; error?: string}>()
  const [busy, setBusy] = useState(false)
  const dirty = source !== (entry.body || entry.default)
  useEffect(() => {
    let active = true
    const timer = window.setTimeout(() => {
      api.settings.previewTemplate(entry.id, source, lang).then(html => {
        if (active) setPreview({html, source, lang})
      }).catch(err => {
        if (active) setPreview({error: errorMessage(err, String(err)), source, lang})
      })
    }, 250)
    return () => {active = false; window.clearTimeout(timer)}
  }, [api, entry.id, source, lang])
  const current = preview?.source === source && preview.lang === lang ? preview : undefined
  async function run(action: () => Promise<void>) {
    setBusy(true)
    try {await action()} catch (err) {toast.error(errorMessage(err, text('saveFailed')))} finally {setBusy(false)}
  }
  async function save(reset: boolean) {
    const saved = await api.settings.saveTemplate(entry.id, source, entry.revision, reset)
    toast.success(text('saved'))
    onSaved(saved)
  }
  return <section className="min-w-0 space-y-3">
    <div className="flex flex-wrap items-center gap-2 border-t pt-3">
      <p className="mr-auto text-sm text-muted-foreground">{text(entry.body ? 'customFile' : 'defaultFile')} {entry.updatedAt > 0 && new Date(entry.updatedAt * 1000).toLocaleString(locale)}</p>
      <Button variant="ghost" size="sm" onClick={() => download(entry.id + '.html',entry.default)}>{text('builtinFile')}</Button>
      {entry.body && <Button variant="ghost" size="sm" onClick={() => download(entry.id + '.html',entry.body)}>{text('currentFile')}</Button>}
      {entry.body && <Button variant="outline" size="sm" disabled={busy} onClick={() => void run(() => save(true))}>{text('resetFile')}</Button>}
      <Button size="sm" disabled={busy || !dirty || !current?.html} onClick={() => void run(() => save(false))}>{text('save')}</Button>
    </div>
    <div className="grid gap-4 lg:grid-cols-2">
      <div className="min-w-0">
        <div className="mb-2 flex min-h-9 items-center justify-between gap-2">
          <label htmlFor="template-html" className="font-medium">HTML</label>
          <Popover>
            <PopoverTrigger asChild><Button variant="outline" size="sm">{text('variables')}</Button></PopoverTrigger>
            <PopoverContent align="end" className="max-h-72 overflow-auto">
              {entry.expressions.map(expr => <code className="break-all text-xs" key={expr}>{expr}</code>)}
            </PopoverContent>
          </Popover>
        </div>
        <Textarea id="template-html" spellCheck={false} disabled={busy} value={source} onChange={e => edit(e.target.value)}
          className="h-[min(60vh,38rem)] field-sizing-fixed font-mono text-sm" />
      </div>
      <div className="min-w-0">
        <div className="mb-2 flex min-h-9 flex-wrap items-center gap-2">
          <h2 className="mr-auto font-medium">{previewLabel}</h2>
          <Select value={lang} onValueChange={value => setLang(value as Locale)}>
            <SelectTrigger aria-label={previewLabel}><SelectValue /></SelectTrigger>
            <SelectContent>{localeMenuOrder.map(l => <SelectItem key={l} value={l}>{localeLabels[l].label}</SelectItem>)}</SelectContent>
          </Select>
          <Button size="sm" variant="outline" disabled={busy || !current?.html} onClick={() => void run(async () => {
            await api.settings.testTemplate(entry.id,source,lang)
            toast.success(adminText(locale,'admin.system-settings')('testSent'))
          })}>{text('testFile')}</Button>
        </div>
        {current?.error && <p role="alert" className="text-destructive">{current.error}</p>}
        <iframe title={previewLabel} sandbox="" referrerPolicy="no-referrer" aria-busy={!current}
          className="h-[min(60vh,38rem)] w-full rounded-lg border bg-white" srcDoc={previewPolicy + (current?.error ? '' : preview?.html ?? '')}/>
      </div>
    </div>
  </section>
}
