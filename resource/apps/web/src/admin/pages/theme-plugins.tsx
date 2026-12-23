import { useConfirmation } from "@gooseforum/ui/components/confirm-dialog"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { useEffect, useState } from 'react'
import { Info, Settings, Trash2, Upload } from 'lucide-react'
import type { GooseAdminApi, PluginEdit, PluginView, ThemeCatalog, ThemePlugin } from '@gooseforum/client'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Switch } from '@gooseforum/ui/components/switch'
import { createAdminText } from '../i18n'
import type { AuthLocale } from '@gooseforum/runtime/i18n/auth'
import { AdminPage } from '../components/admin-page'
import { useAdminPageReady } from '../page-ready'
import { About, TechnicalInfo } from './package-about'
import { PackageGuide } from './package-guide'
import { InstallDialog } from './theme-preflight'
import { Fields } from './theme-settings'

export default function PluginsPage({ api, locale, search = window.location.search, onUrlChange }: { search?: string; onUrlChange?: (url: string) => void; api: GooseAdminApi; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [catalog, setCatalog] = useState<ThemeCatalog>()
  const [selection, setSelection] = useState(() => new URLSearchParams(search).get('digest') ?? '')
  const [retry, setRetry] = useState(0)
  function choose(value: string) {
    setView(undefined)
    setError('')
    setSelection(value)
    const path = '/admin/plugins?' + new URLSearchParams({ digest: value })
    window.history.replaceState(window.history.state, '', path)
    onUrlChange?.(path)
  }
  const [view, setView] = useState<PluginView>()
  const [removing, setRemoving] = useState<ThemePlugin>()
  const [details, setDetails] = useState<ThemePlugin>()
  const [edit, setEdit] = useState<PluginEdit>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [invalid, setInvalid] = useState('')
  const [installing, setInstalling] = useState(false)
  useAdminPageReady(!view && !error)
  const failed = t('loadFailed')
  const missing = t('themeMissing')
  const conflict = t('themeConflict')
  useEffect(() => {
    let disposed = false
    async function load() {
      const themes = await api.themes.list()
      if (disposed) return
      setCatalog(themes)
      if (selection && selection !== 'default' && !themes.packages.some(p => p.digest === selection)) {
        setError(missing)
        return
      }
      const target = selection || themes.active
      const next = await api.themes.plugins(target)
      if (disposed) return
      if (themes.generation !== next.generation) {
        setError(conflict)
        return
      }
      setView(next)
    }
    void load().catch(() => { if (!disposed) setError(failed) })
    return () => { disposed = true }
  }, [api, selection, failed, conflict, missing, retry])
  const themes = [{ id: 'default', name: t('builtInTheme'), version: '', digest: 'default' }, ...(catalog?.packages ?? [])]
  const theme = themes.find(p => p.digest === (selection || catalog?.active))
  const digest = theme?.digest ?? ''

  const about = view?.about?.[digest]
  const slots = view?.slots ?? []
  const plugins = view?.packages ?? []
  const selected = plugins.find(p => p.digest === edit?.plugin)
  const slot = selected?.target ? undefined : slots.find(s => s.id === selected?.slot)
  const active = digest === catalog?.active
  const binding = edit && view?.config.bindings[edit.plugin]
  const slotChanged = edit && slot && JSON.stringify(view?.config.slots[slot.id] ?? {}) !== JSON.stringify(edit.slotValues)
  const refs = removing && view?.references?.[removing.digest] || []
  const occupant = plugins.find(p => p.digest !== edit?.plugin && !!p.target === !!selected?.target &&
    (p.id === selected?.id || (selected?.slot && p.slot === selected.slot)) && view?.config.bindings[p.digest]?.enabled)
  function targetLabel(p: ThemePlugin) {
    if (p.target === 'global') return t('pluginGlobal')
    return [p.target === 'slot' ? t('pluginPortable') : p.theme, p.slot + ' v' + p.contract].filter(Boolean).join(' · ')
  }
  async function removeVersion() {
    if (!removing || !view || busy) return
    setBusy(true)
    setError('')
    try {
      const next = await api.themes.savePlugin({ action: refs.length ? 'disableAll' : 'remove',
        digest, generation: view.generation, plugin: removing.digest, enabled: false, values: {}, slotValues: {} })
      setView(next)
      if (!refs.length) setRemoving(undefined)
    } catch (cause) {
      const {status} = cause as {status?: number}
      setError(t(status === 409 ? 'themeConflict' : status === 412 ? 'themePending' : 'saveFailed'))
      setRemoving(undefined)
    } finally { setBusy(false) }
  }
  const dirty = edit && (slotChanged || edit.enabled !== (binding?.enabled ?? false) || JSON.stringify(edit.values) !== JSON.stringify(binding?.values ?? {}))
  function configure(p: ThemePlugin) {
    if (!view) return
    const binding = view.config.bindings[p.digest]
    setError('')
    setInvalid('')
    setEdit({ digest, generation: view.generation, plugin: p.digest, enabled: binding?.enabled ?? false,
      values: binding?.values ?? {}, slotValues: view.config.slots[p.slot] ?? {} })
  }
  const { ask, confirmation } = useConfirmation()
  async function cancel() {
    if (busy) return
    if (dirty && !await ask({ title: t("themeLeave"), cancel: t("cancel"), confirm: t("close"), destructive: true })) return
    setEdit(undefined)
    setError('')
  }
  async function submit() {
    if (!view || busy || !edit) return
    setBusy(true)
    setError('')
    setInvalid('')
    try {
      const next = await api.themes.savePlugin(edit)
      setView(next)
      setEdit(undefined)
    } catch (cause) {
      const { status, params } = cause as { status?: number; params?: { code?: string; path?: string } }
      const code = params?.code
      if (code === 'pluginTheme' || code === 'pluginSlot' || code === 'pluginContract' || code === 'pluginBusy') setError(t(code))
      else if (status === 409) setError(t('themeConflict'))
      else if (status === 412) setError(t('themePending'))
      else setError(t(status === 422 ? 'themeValue' : 'saveFailed'))
      setInvalid(params?.path ?? '')
    } finally { setBusy(false) }
  }
  async function upload(image: File, update: (key: string) => void) {
    setBusy(true)
    try {
      const { objectName } = await api.pages.uploadImage(image)
      if (!objectName) throw new Error()
      update(objectName)
    } catch { setError(t('saveFailed')) } finally { setBusy(false) }
  }
  return <AdminPage className="min-w-0">
    <header className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="flex items-center gap-2 text-xl font-semibold">{t('plugins')} <Badge variant="secondary">Beta</Badge></h2>
      {catalog && <div className="flex w-full min-w-0 flex-wrap items-center gap-2 sm:w-auto">
        <PackageGuide kind="plugin" locale={locale} docs={about?.links?.docs} />
        <Button size="sm" disabled={busy || !view} onClick={() => setInstalling(true)}><Upload />{t('pluginInstall')}</Button>
      </div>}
    </header>
    {catalog && <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm">
        <span className="text-muted-foreground">{t('pluginContext')}</span>
        <Select value={digest} disabled={busy} onValueChange={choose}>
          <SelectTrigger size="sm" aria-label={t('siteThemes')} className="min-w-0 flex-[1_1_13rem] sm:w-64 sm:flex-none">
            <SelectValue placeholder={t('themeChoose')} />
          </SelectTrigger>
          <SelectContent position="popper" align="start" className="w-[min(21rem,calc(100vw-2rem))] p-1 [&_[role=option]>span]:min-w-0 [&_[data-radix-select-viewport]>div]:!block">
            {themes.map(item => <SelectItem key={item.digest} value={item.digest} textValue={item.name + ' ' + item.version}>
              <span className="truncate" title={item.name}>{item.name}</span>
              {item.version && <span className="shrink-0 text-xs text-muted-foreground">{item.version}</span>}
              {item.digest === catalog.active && <Badge variant="secondary" className="gf-status-success">{t('currentTheme')}</Badge>}
            </SelectItem>)}
          </SelectContent>
        </Select>
        {theme && <Button asChild size="sm" variant="outline">
          <a href={'/admin/themes?digest=' + digest}><Info />{t('themeDetails')}</a>
        </Button>}
    </div>}
    {!view && !error && <Spinner className="mx-auto my-8" />}
    {!edit && error && <div role="alert" className="flex items-center gap-2 text-sm text-destructive">{error}
      <Button size="sm" variant="outline" onClick={() => { setView(undefined); setError(''); setRetry(v => v + 1) }}>{t('themeTryAgain')}</Button>
    </div>}
    {view && <fieldset disabled={busy} className="min-w-0 text-sm wrap-anywhere">
      {!plugins.length && <p className="border-t py-10 text-center text-muted-foreground">{t('pluginNone')}</p>}
      {!!plugins.length && <ul className="divide-y border-t">
        {plugins.map(p => {
          const target = slots.find(s => s.id === p.slot)
          const compatible = p.target === 'global' || (target && target.contract === p.contract &&
            (p.target === 'slot' ? target.standard : !p.theme || p.theme === theme?.id))
          const occupied = p.target === 'slot' && plugins.some(other => !other.target && other.slot === p.slot && view.config.bindings[other.digest]?.enabled)
          const enabled = view.config.bindings[p.digest]?.enabled
          const published = view.published ? !!view.published[p.digest] : enabled && active && compatible && !occupied
          const status = published ? 'pluginEnabled' : enabled ? (p.target || active ? 'pluginPaused' : 'pluginStaged') : compatible ? 'pluginInactive' : 'pluginPending'
          const summary = view.about?.[p.digest]?.summary
          return <li key={p.digest} className="flex flex-wrap items-center gap-2 py-3">
            <div className="min-w-0 flex-1 basis-56">
              <div className="flex flex-wrap items-center gap-2">
                <button onClick={() => setDetails(p)} className="cursor-pointer text-left font-medium hover:underline">{p.name} {p.version}</button>
                <Badge variant={published || compatible ? 'secondary' : 'outline'} className={published ? 'gf-status-success' : undefined}>{t(status)}</Badge>
              </div>
              {summary && <p className="mt-1 text-muted-foreground">{summary}</p>}
              <p className="mt-1 text-muted-foreground">{targetLabel(p)}</p>
              {occupied && <p className="mt-1 text-muted-foreground">{t('pluginBusy')}</p>}
              {!compatible && <p className="mt-1 text-muted-foreground">{t(p.theme && p.theme !== theme?.id ? 'pluginTheme' : target ? 'pluginContract' : 'pluginSlot')}</p>}
            </div>
            <Button size="sm" variant="ghost" onClick={() => setDetails(p)}><Info />{t('aboutPlugin')}</Button>
            {(compatible || p.target) && <Button size="sm" variant="outline" onClick={() => configure(p)}><Settings />{t('settings')}</Button>}
            <Button size="icon-sm" variant="ghost" title={t('pluginUninstall')} aria-label={t('pluginUninstall') + ' ' + p.name + ' ' + p.version}
              onClick={() => { setError(''); setRemoving(p) }}><Trash2 /></Button>
          </li>
        })}
      </ul>}
    </fieldset>}
    {removing && <Dialog open onOpenChange={open => { if (!busy && !open) setRemoving(undefined) }}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="pr-6 wrap-anywhere">{t('pluginUninstall')} · {removing.name} {removing.version}</DialogTitle>
          <DialogDescription>{refs.length ? t('pluginInUse') : t('pluginRemoveHint')}</DialogDescription>
        </DialogHeader>
        {!!refs.length && <ul className="list-inside list-disc text-sm wrap-anywhere">{refs.map(ref => {
          const item = themes.find(p => p.digest === ref)
          return <li key={ref}>{ref === '@site' ? targetLabel(removing) : item ? item.name + ' ' + item.version : ref}</li>
        })}</ul>}
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={() => setRemoving(undefined)}>{t('cancel')}</Button>
          <Button key={refs.length ? 'disable' : 'remove'} variant="destructive" disabled={busy} onClick={removeVersion}>
            {busy && <Spinner />}{t(refs.length ? 'pluginDisableAll' : 'pluginUninstall')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>}
    {installing && view && <InstallDialog t={t} api={api} digest={digest} generation={view.generation} close={() => setInstalling(false)}
      existing={hash => setDetails(plugins.find(p => p.digest === hash))}
      install={async (file, hash) => {
        setView(await api.themes.installPlugin(digest, view.generation, file, hash))
        setError('')
      }} />}
    {details && <Dialog open onOpenChange={open => { if (!open) setDetails(undefined) }}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">{details.name} {details.version}</DialogTitle>
          <DialogDescription className="wrap-anywhere">{targetLabel(details)}</DialogDescription>
        </DialogHeader>
        <About info={view?.about?.[details.digest]} t={t} full />
        <TechnicalInfo t={t} id={details.id} digest={details.digest} />
      </DialogContent>
    </Dialog>}
    {theme && edit && selected && (slot || selected.target) && <Dialog open onOpenChange={open => { if (!open) cancel() }}>
      <DialogContent className="flex max-h-[90dvh] min-w-0 flex-col sm:max-w-xl">
        {confirmation}
        <DialogHeader>
          <DialogTitle className="wrap-anywhere pr-6">{selected.name} {selected.version}</DialogTitle>
          <DialogDescription>{slot ? [theme.name, theme.version, slot.name].join(' ') : targetLabel(selected)}</DialogDescription>
        </DialogHeader>
        <fieldset disabled={busy} className="min-w-0 space-y-4 overflow-y-auto p-1 text-sm wrap-anywhere">
          <div className="flex items-center justify-between gap-2">
            <label className="font-medium" htmlFor="plugin-enable">{t('pluginEnable')}</label>
            <Switch id="plugin-enable" disabled={!!occupant} checked={edit.enabled} onCheckedChange={enabled => setEdit({ ...edit, enabled })} />
          </div>
          {occupant && <p className="text-muted-foreground">{t('pluginBusy')}: {occupant.name} {occupant.version}</p>}
          {!!slot?.fields?.length && <section className="space-y-3 border-t pt-3">
            <h4 className="font-medium">{slot.name}</h4>
            <p className="text-muted-foreground">{t('pluginShared')}</p>
            <Fields fields={slot.fields} values={edit.slotValues} prefix="slot." onChange={slotValues => setEdit({ ...edit, slotValues })} invalid={invalid} upload={upload} t={t} />
          </section>}
          {!!selected.fields?.length && <section className="space-y-3 border-t pt-3">
            <h4 className="font-medium">{selected.name}</h4>
            <Fields fields={selected.fields} values={edit.values} onChange={values => setEdit({ ...edit, values })} invalid={invalid} upload={upload} t={t} />
          </section>}
        </fieldset>
        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={cancel}>{t('cancel')}</Button>
          <Button disabled={busy || !dirty} onClick={() => submit()}>{busy && <Spinner />}{t('save')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>}
  </AdminPage>
}
