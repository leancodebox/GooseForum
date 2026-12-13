import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { useEffect, useState } from 'react'
import { Info, Palette, Puzzle, Settings, Upload } from 'lucide-react'
import type { GooseAdminApi, PluginEdit, PluginView, ThemeCatalog, ThemePlugin } from '@gooseforum/client'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { createAdminText } from '../i18n'
import type { AuthLocale } from '@gooseforum/runtime/i18n/auth'
import { AdminPage } from '../components/admin-page'
import { useAdminPageReady } from '../page-ready'
import { About, AuthorLink, Screenshot, TechnicalInfo } from './package-about'
import { PackageGuide } from './package-guide'
import { InstallDialog } from './theme-preflight'
import { Fields } from './theme-settings'

export default function PluginsPage({ api, locale, search = window.location.search, onUrlChange }: { search?: string; onUrlChange?: (url: string) => void; api: GooseAdminApi; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [catalog, setCatalog] = useState<ThemeCatalog>()
  const [selection, setSelection] = useState(() => new URLSearchParams(search).get('digest') ?? '')
  const [focusSlot, setFocusSlot] = useState(() => new URLSearchParams(search).get('slot'))
  const [retry, setRetry] = useState(0)
  function choose(value: string) {
    setView(undefined)
    setError('')
    setFocusSlot(null)
    setSelection(value)
    const path = '/admin/plugins?' + new URLSearchParams({ digest: value })
    window.history.replaceState(window.history.state, '', path)
    onUrlChange?.(path)
  }
  const [view, setView] = useState<PluginView>()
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
  useEffect(() => {
    if (view && focusSlot) document.getElementById('slot-' + focusSlot)?.scrollIntoView?.({ block: 'center' })
  }, [view, focusSlot])

  const themes = [{ name: t('builtInTheme'), version: '', digest: 'default' }, ...(catalog?.packages ?? [])]
  const theme = themes.find(p => p.digest === (selection || catalog?.active))
  const digest = theme?.digest ?? ''

  const about = view?.about?.[digest]
  const slots = view?.slots ?? []
  const plugins = view?.packages ?? []
  const selected = plugins.find(p => p.digest === edit?.plugin)
  const slot = slots.find(s => s.id === selected?.slot)
  const pending = plugins.filter(p => !slots.some(s => s.id === p.slot && s.contract === p.contract))
  const active = digest === catalog?.active
  const binding = edit && view?.config.bindings[edit.plugin]
  const slotChanged = edit && slot && JSON.stringify(view?.config.slots[slot.id] ?? {}) !== JSON.stringify(edit.slotValues)
  const occupant = plugins.find(p => p.digest !== edit?.plugin && (p.slot === slot?.id || p.id === selected?.id) && view?.config.bindings[p.digest]?.enabled)
  const publish = active && (edit?.enabled || binding?.enabled || (slotChanged && occupant?.slot === slot?.id && occupant))
  function configure(p: ThemePlugin) {
    if (!view) return
    const binding = view.config.bindings[p.digest]
    setError('')
    setInvalid('')
    setEdit({ digest, generation: view.generation, plugin: p.digest, enabled: binding?.enabled ?? false,
      values: binding?.values ?? {}, slotValues: view.config.slots[p.slot] ?? {} })
  }
  function cancel() {
    if (busy) return
    if (edit && (slotChanged || edit.enabled !== (binding?.enabled ?? false) || JSON.stringify(edit.values) !== JSON.stringify(binding?.values ?? {})) && !window.confirm(t('themeLeave'))) return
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
        <Select value={digest} disabled={busy} onValueChange={choose}>
          <SelectTrigger size="sm" aria-label={t('siteThemes')} className="min-w-0 flex-[1_1_13rem] sm:w-64 sm:flex-none">
            <SelectValue placeholder={t('themeChoose')} />
          </SelectTrigger>
          <SelectContent position="popper" align="start" className="w-[min(21rem,calc(100vw-2rem))] p-1 [&_[role=option]>span]:min-w-0 [&_[data-radix-select-viewport]>div]:!block">
            {themes.map(item => <SelectItem key={item.digest} value={item.digest} textValue={item.name + ' ' + item.version}>
              <span className="truncate" title={item.name}>{item.name}</span>
              {item.version && <span className="shrink-0 text-xs text-muted-foreground">{item.version}</span>}
              {item.digest === catalog.active && <Badge variant="secondary" className="gf-status-success">{t('currentTheme')}</Badge>}
              {'hasSlots' in item && item.hasSlots && <span title={t('pluginSlots')}><Puzzle className="size-3.5 text-muted-foreground" aria-label={t('pluginSlots')} /></span>}
            </SelectItem>)}
          </SelectContent>
        </Select>
        {theme && <Button asChild size="sm" variant="outline">
          <a href={'/admin/themes?digest=' + digest}><Info />{t('themeDetails')}</a>
        </Button>}
        {!!slots.length && <Button size="sm" disabled={busy} onClick={() => setInstalling(true)}><Upload />{t('pluginInstall')}</Button>}
      </div>}
    </header>
    {!!slots.length && <p className="text-sm text-muted-foreground">{t('pluginStage')}</p>}
    {!view && !error && <Spinner className="mx-auto my-8" />}
    {!edit && error && <div role="alert" className="flex items-center gap-2 text-sm text-destructive">{error}
      <Button size="sm" variant="outline" onClick={() => { setView(undefined); setError(''); setRetry(v => v + 1) }}>{t('themeTryAgain')}</Button>
    </div>}
    {view && focusSlot && !slots.some(s => s.id === focusSlot) && <p role="alert">{t('pluginSlot')}</p>}
    {view && <fieldset disabled={busy} className="min-w-0 text-sm wrap-anywhere">
      {!slots.length && <section className="space-y-3 border-t py-8 text-center">
        <p className="text-muted-foreground">{t('pluginEmpty')}</p>
        <div className="flex flex-wrap items-center justify-center gap-2">
          <PackageGuide kind="plugin" locale={locale} docs={about?.links?.docs} />
          <Button asChild size="sm" variant="outline">
            <a href="/admin/themes"><Palette />{t('siteThemes')}</a>
          </Button>
        </div>
      </section>}
      {slots.map(s => {
        const info = about?.slots?.[s.id]
        const get = info?.plugins ?? about?.links?.plugins
        const matches = plugins.filter(p => p.slot === s.id && p.contract === s.contract)
        return <section key={s.id} id={'slot-' + s.id} className="space-y-2 border-t py-4" aria-current={focusSlot === s.id ? 'location' : undefined}>
          <h3 className={focusSlot === s.id ? 'font-semibold text-primary' : 'font-semibold'}>{s.name} <code className="text-xs font-normal text-muted-foreground">{s.id} · v{s.contract}</code></h3>
          {info?.description && <p className="text-muted-foreground">{info.description}</p>}
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            {info?.desktop && <Screenshot src={info.desktop} title={t('aboutPosition') + ' · ' + t('aboutDesktop')} />}
            {info?.mobile && <Screenshot src={info.mobile} title={t('aboutPosition') + ' · ' + t('aboutMobile')} />}
            <AuthorLink href={get} label={t('aboutGet')} />
            <PackageGuide kind="plugin" locale={locale} docs={info?.docs ?? about?.links?.docs}
              target={theme && 'id' in theme ? { theme: theme.id, slot: s } : undefined} />
          </div>
          {!matches.length && <p className="text-muted-foreground">{t('pluginNone')}</p>}
          {matches.map(p => <div key={p.digest} className="flex flex-wrap items-center gap-2 py-2">
            <div className="min-w-0 flex-1 basis-48">
              <button onClick={() => setDetails(p)} className="cursor-pointer text-left font-medium hover:underline">{p.name} {p.version}</button>
              <p className="text-xs text-muted-foreground">{view.about?.[p.digest]?.summary}</p>
            </div>
            <Button size="sm" variant="ghost" onClick={() => setDetails(p)}>{t('aboutPlugin')}</Button>
            <Badge variant="secondary">{t(view.config.bindings[p.digest]?.enabled ? active ? 'pluginEnabled' : 'pluginStaged' : 'pluginInactive')}</Badge>
            <Button size="sm" variant="outline" onClick={() => configure(p)}><Settings />{t('settings')}</Button>
          </div>)}
        </section>
      })}
      {!!pending.length && <section className="space-y-2 border-t pt-3">
        <h3 className="font-semibold">{t('pluginPending')}</h3>
        {pending.map(p => <p key={p.digest}><button className="cursor-pointer underline" onClick={() => setDetails(p)}>{p.name} {p.version}</button> · {p.slot} v{p.contract} · {t(slots.some(s => s.id === p.slot) ? 'pluginContract' : 'pluginSlot')}</p>)}
      </section>}

    </fieldset>}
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
          <DialogDescription className="wrap-anywhere">{theme?.name} · {details.slot} v{details.contract}</DialogDescription>
        </DialogHeader>
        <About info={view?.about?.[details.digest]} t={t} full />
        <TechnicalInfo t={t} id={details.id} digest={details.digest} />
      </DialogContent>
    </Dialog>}
    {theme && edit && selected && slot && <Dialog open onOpenChange={open => { if (!open) cancel() }}>
      <DialogContent className="flex max-h-[90dvh] min-w-0 flex-col sm:max-w-xl">
        <DialogHeader>
          <DialogTitle className="wrap-anywhere pr-6">{selected.name} {selected.version}</DialogTitle>
          <DialogDescription>{theme.name} {theme.version} · {slot.name}</DialogDescription>
        </DialogHeader>
        <fieldset disabled={busy} className="min-w-0 space-y-4 overflow-y-auto p-1 text-sm wrap-anywhere">
          <label className="flex items-center gap-2">
            <input type="checkbox" className="size-4" disabled={!!occupant} checked={edit.enabled} onChange={e => setEdit({ ...edit, enabled: e.target.checked })} />
            {t('pluginEnable')}
          </label>
          {occupant && <p className="text-muted-foreground">{t('pluginBusy')}: {occupant.name} {occupant.version}</p>}
          {!!slot.fields?.length && <section className="space-y-3 border-t pt-3">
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
          <Button disabled={busy} onClick={() => submit()}>{busy && <Spinner />}{t(publish ? 'themePublish' : 'save')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>}
  </AdminPage>
}
