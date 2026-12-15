import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@gooseforum/ui/components/dropdown-menu'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { useEffect, useState } from 'react'
import { ExternalLink, Info, Server, Puzzle, RefreshCw, Ellipsis, Palette, Settings, Trash2, Upload } from 'lucide-react'
import { About, AuthorLink, Screenshot, TechnicalInfo, builtinAbout } from './package-about'
import { PackageGuide } from './package-guide'
import { ThemeSettings } from './theme-settings'
import type { GooseAdminApi, ThemeCheck, PluginView } from '@gooseforum/client'
import type { AuthLocale } from '@gooseforum/runtime/i18n/auth'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { InstallDialog, ChangePreview } from './theme-preflight'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { AdminPage } from '../components/admin-page'
import { createAdminText } from '../i18n'
import { useAdminPageReady } from '../page-ready'

type Catalog = Awaited<ReturnType<GooseAdminApi['themes']['list']>>
type Theme = Catalog['packages'][number]
type Action = { kind: 'activate' | 'remove'; theme: Theme; generation: number }

export default function ThemesPage({ api, locale, search = window.location.search, onUrlChange }: { search?: string; onUrlChange?: (url: string) => void; api: GooseAdminApi; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [catalog, setCatalog] = useState<Catalog>()
  const [action, setAction] = useState<Action>()
  const [detail, setDetail] = useState(() => new URLSearchParams(search).get('digest'))
  const [editing, setEditing] = useState<Theme>()
  const [retry, setRetry] = useState(0)
  function inspect(digest: string | null) {
    const path = '/admin/themes' + (digest ? '?' + new URLSearchParams({ digest }) : '')
    window.history.replaceState(window.history.state, '', path)
    onUrlChange?.(path)
    setDetail(digest)
  }
  const [installing, setInstalling] = useState(false)
  const [check, setCheck] = useState<ThemeCheck>()
  const [attempt, setAttempt] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useAdminPageReady(!catalog && !error, !catalog ? error : undefined)
  const loadFailed = t('loadFailed')
  useEffect(() => {
    let disposed = false
    api.themes.list().then(data => {
      if (!disposed) setCatalog(data)
    }).catch(() => {
      if (!disposed) setError(loadFailed)
    })
    return () => { disposed = true }
  }, [api, loadFailed, retry])

  const conflict = t('themeConflict')
  const invalid = t('themeInvalid')
  const pending = t('themePending')
  useEffect(() => {
    if (!action || action.kind === 'remove') return
    let stopped = false
    setError('')
    setCheck(undefined)
    api.themes.check(action.kind, action.theme.digest, action.generation)
      .then(value => { if (!stopped) setCheck(value) })
      .catch(cause => {
        if (!stopped) setError(cause.status === 409 ? conflict : cause.status === 412 ? pending : invalid)
      })
    return () => { stopped = true }
  }, [api, action, attempt, conflict, pending, invalid])

  function close() {
    setCheck(undefined)
    setAction(undefined)
    setError('')
  }

  async function submit() {
    if (!catalog || !action || busy) return
    setBusy(true)
    setError('')
    try {
      const next = await api.themes.change(action.kind, action.theme.digest, action.generation)
      document.documentElement.toggleAttribute('data-external-site', !next.fallback && next.active !== 'default')
      setCatalog(next)
      inspect(null)
      close()
    } catch (cause) {
      const status = (cause as { status?: number }).status
      if (status === 409) setError(t('themeConflict'))
      else if (status === 412) setError(t('themePending'))
      else if (status === 422 || status === 400 || status === 413) setError(t('themeInvalid'))
      else setError(t('saveFailed'))
    } finally {
      setBusy(false)
    }
  }

  const labels = { install: t('installTheme'), activate: t('activateTheme'), remove: t('remove') }
  const builtin: Theme = { id: 'default', name: t('builtInTheme'), version: '', digest: 'default' }
  const themes = [builtin, ...(catalog?.packages ?? [])]
  const active = themes.find(p => p.digest === catalog?.active)
  const selected = themes.find(p => p.digest === detail)
  const groups = new Map<string, Theme[]>()
  for (const theme of themes) groups.set(theme.id, [...(groups.get(theme.id) ?? []), theme])
  function controls(theme: Theme, full: boolean) {
    if (!catalog) return null
    const current = theme === active
    const setup = theme.hasFields && (full || current || theme.needsSetup)
    const plugins = '/admin/plugins?digest=' + theme.digest
    const remove = () => setAction({ kind: 'remove', theme, generation: catalog.generation })
    return <div className="flex flex-wrap items-center justify-end gap-2">
      {setup && <Button size="sm" variant="outline" disabled={catalog.fallback || theme.invalidFields} onClick={() => setEditing(theme)}>
        <Settings />{theme.needsSetup ? t('themeSetup') : t('settings')}
      </Button>}
      {!current && !theme.invalidFields && !theme.needsSetup && <Button size="sm" variant="outline" onClick={() => setAction({ kind: 'activate', theme, generation: catalog.generation })}>{labels.activate}</Button>}
      {full ? <>
        {theme !== builtin && <Button asChild size="sm" variant="outline"><a href={plugins}><Puzzle />{t('pluginManage')}</a></Button>}
        {!current && theme !== builtin && <Button variant="ghost" size="icon-sm" title={labels.remove} aria-label={labels.remove} onClick={remove}><Trash2 /></Button>}
      </> : <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button size="icon-sm" variant="ghost" title={t('actions')} aria-label={theme.name + ' ' + t('actions')}><Ellipsis /></Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => inspect(theme.digest)}><Info />{t('themeDetails')}</DropdownMenuItem>
          {theme.hasFields && !setup && <DropdownMenuItem disabled={catalog.fallback || theme.invalidFields} onSelect={() => setEditing(theme)}><Settings />{t('settings')}</DropdownMenuItem>}
          {theme !== builtin && <DropdownMenuItem asChild><a href={plugins}><Puzzle />{t('pluginManage')}</a></DropdownMenuItem>}
          {!current && theme !== builtin && <DropdownMenuItem variant="destructive" onSelect={remove}><Trash2 />{labels.remove}</DropdownMenuItem>}
        </DropdownMenuContent>
      </DropdownMenu>}
    </div>
  }
  return <AdminPage className="min-w-0">
    <header className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-xl font-semibold">{t('siteThemes')}</h2>
      <div className="flex flex-wrap items-center gap-2">
        <Button asChild variant="ghost" size="sm" className="text-muted-foreground">
          <a href="/" target="_blank" rel="noopener"><ExternalLink />{t('openSite')}</a>
        </Button>
        <PackageGuide kind="theme" locale={locale} />
        <Button size="sm" disabled={!catalog} onClick={() => setInstalling(true)}>
          <Upload />{labels.install}
        </Button>
      </div>
    </header>
    {!catalog && (error ? <div role="alert">{error} <Button variant="outline" onClick={() => { setError(''); setRetry(n => n + 1) }}>{t('themeTryAgain')}</Button></div> : <Spinner className="mx-auto my-8" />)}
    {catalog && active && <>
      {catalog.fallback && <p role="alert" className="text-sm text-destructive">{t('themeTarget')}: {active.name} · {t('themeInvalid')}</p>}
      <ul aria-label={t('siteThemes')} className="divide-y border-t text-sm">
        {[...groups.values()].map(group => {
          const theme = group.find(item => item === active) ?? group[group.length - 1]
          const about = theme === builtin ? builtinAbout : catalog.about?.[theme.digest]
          return <li key={theme.id} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-2 py-2.5 md:grid-cols-[minmax(0,1fr)_18%_18%_10rem]">
            <div className="flex min-w-0 items-center gap-3 wrap-anywhere">
              <Palette className="hidden size-5 shrink-0 text-muted-foreground sm:block" />
              <div className="min-w-0">
                <button className="cursor-pointer text-left font-medium hover:underline" onClick={() => inspect(theme.digest)}>{theme.name}</button>
                {theme.version && <span className="ml-2 text-xs text-muted-foreground md:hidden">{theme.version}</span>}
                {about?.author && <p className="text-xs text-muted-foreground">{about.author}</p>}
                {theme.invalidFields && <p className="text-destructive">{t('themeInvalid')}</p>}
              </div>
            </div>
            <span className="hidden text-muted-foreground wrap-anywhere md:block">{theme.version || '–'}</span>
            <div className="max-md:empty:hidden">
              {theme === active && (catalog.fallback
                ? <Badge variant="destructive">{t('themeFallback')}</Badge>
                : <Badge variant="secondary" className="gf-status-success">{t('currentTheme')}</Badge>)}
            </div>
            <div className="col-start-2 row-start-1 row-span-2 md:col-start-4 md:row-span-1">{controls(theme, false)}</div>
          </li>
        })}
      </ul>
      <ThemeSync api={api} locale={locale} catalog={catalog} onChange={setCatalog} />
      {detail && !selected && <p role="alert">{t('themeMissing')} <Button variant="ghost" onClick={() => inspect(null)}>{t('close')}</Button></p>}
      {selected && !editing && !action && <Dialog open onOpenChange={open => { if (!open) inspect(null) }}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>{t('themeDetails')}</DialogTitle>
            <DialogDescription className="wrap-anywhere">{selected.name} {selected.version}</DialogDescription>
          </DialogHeader>
          {selected !== builtin && <div className="grid min-w-0 gap-2 text-sm">
            {t('themeVersions')}
            <Select value={selected.digest} onValueChange={inspect}>
              <SelectTrigger aria-label={t('themeVersions')} className="w-full min-w-0"><SelectValue /></SelectTrigger>
              <SelectContent position="popper" className="p-1">
                {groups.get(selected.id)?.map(v => <SelectItem key={v.digest} value={v.digest}>
                  {v.version}{v === active && ' · ' + t('currentTheme')}
                </SelectItem>)}
              </SelectContent>
            </Select>
          </div>}
          <About info={selected === builtin ? builtinAbout : catalog.about?.[selected.digest]} t={t} full />
          {selected.invalidFields && <p className="text-destructive">{t('themeInvalid')}</p>}
          <SlotSummary key={selected.digest} api={api} theme={selected} generation={catalog.generation} locale={locale} />
          <TechnicalInfo t={t} id={selected.id} digest={selected === builtin ? undefined : selected.digest} />
          {!selected.shared && selected !== builtin && <p className="text-sm text-muted-foreground">{t('themeLegacy')}</p>}
          {controls(selected, true)}
        </DialogContent>
      </Dialog>}
      {editing && <ThemeSettings api={api} t={t} catalog={catalog} theme={editing} close={next => {
        if (next) setCatalog(next)
        setEditing(undefined)
      }} />}
    </>}
    {installing && catalog && <InstallDialog api={api} t={t} generation={catalog.generation} close={() => setInstalling(false)}
      existing={inspect} install={async (file, digest) => {
        const next = await api.themes.install(file, catalog.generation, digest)
        setCatalog(next)
        inspect(digest)
      }} />}
    <Dialog open={!!action} onOpenChange={open => { if (!open && !busy) close() }}>
      {action && <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">{labels[action.kind]}{' · ' + action.theme.name + ' ' + action.theme.version}</DialogTitle>
          <DialogDescription>{action.kind === 'remove' ? t('removeThemeHint') : t('themeSwitchHint')}</DialogDescription>
        </DialogHeader>
        {action.generation !== catalog?.generation ? <p role="alert">{conflict}</p> : <>
          {check && catalog && <ChangePreview check={check} catalog={catalog} t={t} />}
          {action.kind !== 'remove' && !check && !error && <Spinner />}
          {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          {action.kind !== 'remove' && (check?.pending || error) && <Button variant="outline" disabled={busy} onClick={() => setAttempt(n => n + 1)}>{t('themeTryAgain')}</Button>}
        </>}
        <DialogFooter>
          <Button variant="outline" onClick={close} disabled={busy}>{t('cancel')}</Button>
          <Button variant={action.kind === 'remove' ? 'destructive' : 'default'} disabled={busy || action.generation !== catalog?.generation || (action.kind !== 'remove' && (!check || check.pending || !!error))} onClick={submit}>
            {busy && <Spinner />}{labels[action.kind]}
          </Button>
        </DialogFooter>
      </DialogContent>}
    </Dialog>
  </AdminPage>
}

function SlotSummary({ api, theme, generation, locale }: { api: GooseAdminApi; theme: Theme; generation: number; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [view, setView] = useState<PluginView>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (!theme.hasSlots) return
    let disposed = false
    api.themes.plugins(theme.digest).then(result => {
      if (!disposed) { setView(result); setFailed(result.generation !== generation) }
    }).catch(() => { if (!disposed) setFailed(true) })
    return () => { disposed = true }
  }, [api, generation, theme.digest, theme.hasSlots])
  if (!theme.hasSlots || failed) return <p className="text-sm text-muted-foreground">{failed ? t('loadFailed') : t('pluginEmpty')}</p>
  if (!view || view.generation !== generation) return <Spinner />
  const about = view.about?.[theme.digest]
  return <section className="border-t pt-3 text-sm wrap-anywhere">
    <h3 className="font-medium">{t('pluginSlots')} {view.slots?.length ?? 0}</h3>
    <ul className="divide-y">
      {view.slots?.map(s => {
        const info = about?.slots?.[s.id]
        const get = info?.plugins ?? about?.links?.plugins
        return <li key={s.id} className="space-y-1 py-2">
          <div>{s.name} <code className="text-xs text-muted-foreground">{s.id} · v{s.contract}</code></div>
          {info?.description && <p className="text-muted-foreground">{info.description}</p>}
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            {info?.desktop && <Screenshot src={info.desktop} title={t('aboutPosition') + ' · ' + t('aboutDesktop')} />}
            {info?.mobile && <Screenshot src={info.mobile} title={t('aboutPosition') + ' · ' + t('aboutMobile')} />}
            <AuthorLink href={get} label={t('aboutGet')} />
            <PackageGuide kind="plugin" locale={locale} docs={info?.docs ?? about?.links?.docs}
              target={{ theme: theme.id, slot: s }} />
          </div>
        </li>
      })}
    </ul>
  </section>
}

type Nodes = Awaited<ReturnType<GooseAdminApi['dashboard']['nodes']>>

function ThemeSync({ api, locale, catalog, onChange }: {
  api: GooseAdminApi
  locale: AuthLocale
  catalog: Catalog
  onChange: (next: Catalog) => void
}) {
  const t = createAdminText(locale)
  const [report, setReport] = useState<Nodes>()
  const [failed, setFailed] = useState(false)
  const [refreshing, setRefreshing] = useState(false)
  useEffect(() => {
    let stopped = false
    let timer: number
    async function poll() {
      try {
        const nodes = await api.dashboard.nodes()
        if (stopped) return
        setReport(nodes)
        setFailed(false)
        if (nodes.nodes.some(node => node.theme && node.theme.generation > catalog.generation)) {
          const fresh = await api.themes.list()
          if (!stopped && fresh.generation > catalog.generation) onChange(fresh)
        }
      } catch {
        if (!stopped) setFailed(true)
      }
      if (!stopped) timer = window.setTimeout(poll, 10000)
    }
    void poll()
    return () => { stopped = true; window.clearTimeout(timer) }
  }, [api, catalog, onChange])

  async function resync() {
    setRefreshing(true)
    try {
      onChange(await api.themes.resync())
    } catch {
      setFailed(true)
    } finally {
      setRefreshing(false)
    }
  }

  const live = report?.nodes.filter(n => n.state === 'ready') ?? []
  const appliedCount = live.filter(({ theme }) => theme && !theme.error && theme.revision === catalog.revision &&
    theme.digest === catalog.active && theme.settingsHash === catalog.settingsHash).length
  const problems = report?.nodes.filter(n => n.state === 'lost' || (n.state === 'ready' && n.theme?.error)) ?? []
  const pending = appliedCount !== live.length || live.some(n => n.theme?.generation !== catalog.generation)
  if (!failed && !problems.length && !report?.incomplete && !pending && !catalog.fallback) return null
  return <div className="flex flex-wrap items-center gap-2 border-t pt-2 text-sm">
    <p role="alert" className="mr-auto wrap-anywhere">
      {failed || problems.length ? t('themeSyncFailed') : report?.incomplete ? t('nodePartial') : t('themePending')}
      {!!problems.length && ': ' + problems.map(n => n.name).join(', ')}
    </p>
    <Button asChild variant="ghost" size="sm"><a href="/admin/cluster"><Server />{t('clusterNodes')}</a></Button>
    <Button size="sm" variant="outline" disabled={refreshing} onClick={resync}>
      <RefreshCw className={refreshing ? 'animate-spin' : undefined} />{t('themeRetry')}
    </Button>
  </div>
}
