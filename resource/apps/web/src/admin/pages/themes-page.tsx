import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { useEffect, useState } from 'react'
import { ExternalLink, Info, Server, Puzzle, RefreshCw, RotateCcw, Settings, Trash2, Upload } from 'lucide-react'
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
type Action = { kind: 'activate' | 'remove'; theme: Theme; generation: number } | { kind: 'rollback'; theme: Theme; generation: number; revision?: number }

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
    api.themes.check(action.kind, action.theme.digest, action.generation, action.kind === 'rollback' ? action.revision : undefined)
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
      const next = action.kind === 'rollback'
        ? await api.themes.change(action.kind, action.theme.digest, action.generation, action.revision)
        : await api.themes.change(action.kind, action.theme.digest, action.generation)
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

  const labels = { install: t('installTheme'), activate: t('activateTheme'), rollback: t('rollbackTheme'), remove: t('remove') }
  const builtin: Theme = { id: 'default', name: t('builtInTheme'), version: '', digest: 'default' }
  const themes = [builtin, ...(catalog?.packages ?? [])]
  const active = themes.find(p => p.digest === catalog?.active)
  const previous = themes.find(p => p.digest === catalog?.previous)
  const selected = themes.find(p => p.digest === detail)
  const groups = new Map<string, Theme[]>()
  for (const theme of themes) groups.set(theme.id, [...(groups.get(theme.id) ?? []), theme])
  const others = [...groups.values()].filter(group => group[0].id !== active?.id)
  function detailsButton(theme: Theme) {
    return <Button size="sm" variant="outline" onClick={() => inspect(theme.digest)}>
      <Info />{t('themeDetails')}
    </Button>
  }
  function controls(theme: Theme, full: boolean) {
    if (!catalog) return null
    const current = theme.digest === catalog.active
    return <div className="flex flex-wrap items-center gap-2">
      {theme.hasFields && <Button size="sm" variant="outline" disabled={catalog.fallback || theme.invalidFields} onClick={() => setEditing(theme)}>
        <Settings />{theme.needsSetup ? t('themeSetup') : t('settings')}
      </Button>}
      {full && theme !== builtin && <Button asChild size="sm" variant="outline">
        <a href={'/admin/plugins?digest=' + theme.digest}><Puzzle />{t('pluginManage')}</a>
      </Button>}
      {!full && detailsButton(theme)}
      {!current && !theme.invalidFields && !theme.needsSetup && <Button size="sm" variant="outline" onClick={() => setAction({ kind: 'activate', theme, generation: catalog.generation })}>{labels.activate}</Button>}
      {full && !current && theme !== previous && theme !== builtin && <Button variant="ghost" size="icon-sm" title={labels.remove}
        aria-label={labels.remove + ' ' + theme.name} onClick={() => setAction({ kind: 'remove', theme, generation: catalog.generation })}><Trash2 /></Button>}
    </div>
  }
  return <AdminPage className="min-w-0">
    <header className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-xl font-semibold">{t('siteThemes')}</h2>
      <div className="flex flex-wrap items-center gap-2">
        <PackageGuide kind="theme" locale={locale} />
        <Button size="sm" disabled={!catalog} onClick={() => setInstalling(true)}>
          <Upload />{labels.install}
        </Button>
      </div>
    </header>
    {!catalog && (error ? <div role="alert">{error} <Button variant="outline" onClick={() => { setError(''); setRetry(n => n + 1) }}>{t('themeTryAgain')}</Button></div> : <Spinner className="mx-auto my-8" />)}
    {catalog && active && <>
      <section className="space-y-3 border-t pt-4">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="text-lg font-semibold wrap-anywhere">{active.name} {active.version}</h3>
          {catalog.fallback ? <Badge variant="destructive">{t('themeFallback')}</Badge> : <Badge variant="secondary" className="gf-status-success">{t('currentTheme')}</Badge>}
          <div className="flex flex-wrap items-center gap-2 sm:ml-auto">
            <Button asChild variant="ghost" size="sm" className="text-muted-foreground">
              <a href="/" target="_blank" rel="noopener"><ExternalLink />{t('openSite')}</a>
            </Button>
            {detailsButton(active)}
          </div>
        </div>
        {catalog.fallback && <p role="alert" className="text-sm text-destructive">{t('themeTarget')}: {active.name} · {t('themeInvalid')}</p>}
        <About info={active === builtin ? builtinAbout : catalog.about?.[active.digest]} t={t} />
        {active !== builtin && controls(active, true)}
      </section>
      <ThemeSync api={api} locale={locale} catalog={catalog} onChange={setCatalog} />
      {!!others.length && <section className="border-t pt-4">
        <h3 className="font-semibold">{t('themeOther')}</h3>
        <ul aria-label={t('themeOther')} className="divide-y">{others.map(group => {
          const theme = group[group.length - 1]
          return <li key={theme.id} className="flex flex-wrap items-center justify-between gap-2 py-3 text-sm">
            <div className="min-w-0 wrap-anywhere">
              <span className="font-medium">{theme.name} {theme.version}</span>
              {group.length > 1 && <span className="text-muted-foreground"> · {t('themeVersions')} {group.length}</span>}
              {catalog.about?.[theme.digest]?.summary && <p className="text-muted-foreground">{catalog.about[theme.digest].summary}</p>}
              {theme.invalidFields && <p className="text-destructive">{t('themeInvalid')}</p>}
            </div>
            {controls(theme, false)}
          </li>
        })}</ul>
      </section>}
      {previous && <section className="flex flex-wrap items-center gap-3 border-t pt-3 text-sm">
        <h3 className="font-semibold">{t('themeLastRelease')} {catalog.previousRevision != null && 'r' + catalog.previousRevision}</h3>
        <button className="cursor-pointer wrap-anywhere hover:underline" onClick={() => inspect(previous.digest)}>{previous.name} {previous.version}</button>
        <Button size="sm" className="ml-auto" variant="outline" onClick={() => setAction({ kind: 'rollback', theme: previous, generation: catalog.generation, revision: catalog.previousRevision })}>
          <RotateCcw />{labels.rollback}
        </Button>
      </section>}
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
                  {v.version}{v === active && ' · ' + t('currentTheme')}{v === previous && ' · ' + t('previousTheme')}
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
          <DialogDescription>{action.kind === 'remove' ? t('removeThemeHint') : action.kind === 'rollback' ? t('themeRestore') : t('themeSwitchHint')}</DialogDescription>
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
  const local = report?.nodes.find(n => n.instanceId === report.instanceId)?.theme
  return <section className="space-y-3 border-t pt-4 text-sm">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-base font-semibold">{t('themeSync')}</h3>
        <span className="text-xs text-muted-foreground">{t('themeTarget')} r{catalog.revision}</span>
        {report && !failed && <>
          <Badge variant="secondary">{appliedCount}/{live.length} {t('themeApplied')}</Badge>
          {live.some(n => n.theme?.generation !== catalog.generation) && <Badge variant="outline">{t('themePending')}</Badge>}
        </>}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <Button asChild variant="ghost" size="sm" className="text-muted-foreground">
          <a href="/admin/cluster"><Server />{t('clusterNodes')}</a>
        </Button>
        <Button size="sm" variant="outline" disabled={refreshing} onClick={resync}>
          <RefreshCw className={refreshing ? 'animate-spin' : undefined} />{t('themeRetry')}
        </Button>
      </div>
    </div>
    {catalog.fallback && local && <p>{t('currentTheme')}: {local.id} {local.version} · r{local.revision}</p>}
    {failed && <p role="alert" className="text-destructive">{t('themeSyncFailed')}</p>}
    {report?.incomplete && <p role="alert" className="text-destructive">{t('nodePartial')}</p>}
    {problems.length > 0 && <p role="alert" className="text-destructive wrap-anywhere">{t('themeSyncFailed')}: {problems.map(n => n.name).join(', ')}</p>}
    {report && !failed && <ul className="divide-y rounded-md border text-sm">
      {report.nodes.map(node => {
        const theme = node.theme
        const applied = theme && theme.revision === catalog.revision && theme.digest === catalog.active && theme.settingsHash === catalog.settingsHash
        const state = { starting: t('nodeStarting'), draining: t('nodeDraining'), stopped: t('nodeStopped'), lost: t('nodeLost'),
          ready: theme?.error ? t('themeSyncFailed') : applied ? t('themeApplied') : t('themePending') }
        return <li key={node.instanceId} className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 px-3 py-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)_auto] sm:px-4">
          <div className="min-w-0 wrap-anywhere">{node.name} <code className="text-xs text-muted-foreground">{node.instanceId.slice(0, 8)}</code></div>
          {theme && <div className="col-span-2 text-xs text-muted-foreground wrap-anywhere sm:col-span-1">{theme.id} {theme.version} · r{theme.revision} · {t('themeAssets')} {theme.ready}/{theme.total}
            {theme.generation !== catalog.generation && ' · ' + t('themePending')}
            {' · ' + t('plugins') + ' ' + (theme.pluginRuntime ? theme.pluginAssets?.length ?? 0 : t('notAvailable'))}
            {!theme.profiles && catalog.settingsHash && ' · ' + t('notAvailable')}
          </div>}
          <Badge className={'col-start-2 row-start-1 sm:col-start-3' + (node.state === 'ready' && applied && !theme?.error ? ' gf-status-success' : '')} variant={theme?.error || node.state === 'lost' ? 'destructive' : 'secondary'}>{state[node.state]} {theme?.error}</Badge>
        </li>
      })}
    </ul>}
  </section>
}
