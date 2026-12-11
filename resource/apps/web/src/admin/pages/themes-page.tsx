import { useEffect, useState } from 'react'
import { RefreshCw, RotateCcw, Settings, Trash2, Upload } from 'lucide-react'
import { ThemeSettings } from './theme-settings'
import { ThemePlugins } from './theme-plugins'
import type { GooseAdminApi } from '@gooseforum/client'
import type { AuthLocale } from '@gooseforum/runtime/i18n/auth'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Input } from '@gooseforum/ui/components/input'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { AdminPage } from '../components/admin-page'
import { createAdminText } from '../i18n'
import { useAdminPageReady } from '../page-ready'

type Catalog = Awaited<ReturnType<GooseAdminApi['themes']['list']>>
type Theme = Catalog['packages'][number]
type Action = { kind: 'install' } | { kind: 'activate' | 'remove'; theme: Theme } | { kind: 'rollback'; theme: Theme; generation: number; revision?: number }

export default function ThemesPage({ api, locale }: { api: GooseAdminApi; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [catalog, setCatalog] = useState<Catalog>()
  const [plugins, setPlugins] = useState<Theme>()
  const [action, setAction] = useState<Action>()
  const [editing, setEditing] = useState(() => new URLSearchParams(window.location.search).get('digest'))
  const target = catalog?.packages.find(p => p.digest === editing && p.hasFields)
  function edit(digest: string | null) {
    const url = new URL(window.location.href)
    if (digest) url.searchParams.set('digest', digest)
    else url.searchParams.delete('digest')
    window.history.replaceState(window.history.state, '', url)
    setEditing(digest)
  }
  const [file, setFile] = useState<File>()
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
  }, [api, loadFailed])

  function close() {
    setFile(undefined)
    setAction(undefined)
    setError('')
  }

  async function submit() {
    if (!catalog || !action || busy) return
    setBusy(true)
    setError('')
    try {
      let next: Catalog
      if (action.kind === 'install') {
        if (!file) return
        next = await api.themes.install(file, catalog.generation)
      } else {
        next = action.kind === 'rollback'
          ? await api.themes.change(action.kind, action.theme.digest, action.generation, action.revision)
          : await api.themes.change(action.kind, action.theme.digest, catalog.generation)
      }
      document.documentElement.toggleAttribute('data-external-site', !next.fallback && next.active !== 'default')
      setCatalog(next)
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
  return <AdminPage className="min-w-0">
    <header className="flex flex-wrap items-center justify-between gap-2">
      <h2 className="text-xl font-semibold">{t('siteThemes')}</h2>
      <Button size="sm" disabled={!catalog} onClick={() => setAction({ kind: 'install' })}>
        <Upload />{labels.install}
      </Button>
    </header>
    {!catalog && (error ? <p role="alert">{error}</p> : <Spinner className="mx-auto my-8" />)}
    {catalog && <ul className="divide-y rounded-md border bg-background">
      {[builtin, ...catalog.packages].map(theme => {
        const unavailable = catalog.fallback && theme.digest === catalog.active
        const active = !unavailable && theme.digest === catalog.active
        const previous = theme.digest === catalog.previous
        return <li key={theme.digest} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2 text-sm font-medium wrap-anywhere">
              {theme.name}
              {theme.version && <span className="text-muted-foreground">{theme.version}</span>}
              {active && <Badge className="bg-emerald-500/10 text-emerald-700 dark:text-emerald-400">{t('currentTheme')}</Badge>}
              {unavailable && <span role="alert" className="text-destructive">{t('themeInvalid')}</span>}
              {!theme.shared && theme !== builtin && <span className="text-xs text-muted-foreground">{t('themeLegacy')}</span>}
              {previous && <Badge variant="secondary">{t('previousTheme')}</Badge>}
            </div>
            <div className="text-xs text-muted-foreground wrap-anywhere">
              {theme.id}{theme.version && <code title={theme.digest}> · SHA-256 {theme.digest.slice(0, 12)}</code>}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" variant="ghost" onClick={() => setPlugins(theme)}>
              {t('plugins')} <Badge variant="secondary">Beta</Badge>
            </Button>
            {theme.invalidFields && <Badge variant="destructive">{t('themeInvalid')}</Badge>}
            {theme.hasFields && <Button size="sm" variant="outline" disabled={catalog.fallback} onClick={() => edit(theme.digest)}>
              <Settings />{theme.needsSetup ? t('themeSetup') : t('settings')}
            </Button>}
            {!active && !theme.invalidFields && !theme.needsSetup && <Button size="sm" variant="outline" onClick={() => setAction({ kind: 'activate', theme })}>
              {labels.activate}
            </Button>}
            {previous && <Button size="sm" variant="outline" onClick={() => setAction({ kind: 'rollback', theme, generation: catalog.generation, revision: catalog.previousRevision })}>
              <RotateCcw />{labels.rollback}{catalog.previousRevision != null && ' r' + catalog.previousRevision}
            </Button>}
            {!active && !previous && !unavailable && theme !== builtin && <Button variant="ghost" size="icon-sm" title={labels.remove}
              aria-label={labels.remove + ' ' + theme.name} onClick={() => setAction({ kind: 'remove', theme })}><Trash2 /></Button>}
          </div>
        </li>
      })}
    </ul>}
    {plugins && <ThemePlugins api={api} t={t} theme={plugins} close={() => setPlugins(undefined)} onChange={setCatalog} />}
    {catalog && target && <ThemeSettings api={api} t={t} catalog={catalog} theme={target} close={next => {
      if (next) setCatalog(next)
      edit(null)
    }} />}
    {catalog && <ThemeSync api={api} locale={locale} catalog={catalog} onChange={setCatalog} />}
    <Dialog open={!!action} onOpenChange={open => { if (!open && !busy) close() }}>
      {action && <DialogContent>
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">{labels[action.kind]}{action.kind !== 'install' && ' · ' + action.theme.name + ' ' + action.theme.version}</DialogTitle>
          <DialogDescription>{action.kind === 'install' ? t('themeUploadHint') : action.kind === 'remove' ? t('removeThemeHint') : action.kind === 'rollback' ? t('themeRestore') : t('themeSwitchHint')}</DialogDescription>
        </DialogHeader>
        {action.kind === 'install' && <Input type="file" accept=".zip" aria-label="ZIP" disabled={busy}
          onChange={event => { setFile(event.target.files?.[0]); setError('') }} />}
        {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
        <DialogFooter>
          <Button variant="outline" onClick={close} disabled={busy}>{t('cancel')}</Button>
          <Button variant={action.kind === 'remove' ? 'destructive' : 'default'} disabled={busy || (action.kind === 'install' && !file)} onClick={submit}>
            {busy && <Spinner />}{labels[action.kind]}
          </Button>
        </DialogFooter>
      </DialogContent>}
    </Dialog>
  </AdminPage>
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

  return <section className="mt-2 space-y-2">
    <div className="flex flex-wrap items-center gap-3">
      <h3 className="font-semibold">{t('themeSync')}</h3>
      <span className="text-xs text-muted-foreground">{t('themeTarget')} r{catalog.revision}</span>
      <Button size="sm" variant="outline" className="ml-auto" disabled={refreshing} onClick={resync}>
        <RefreshCw className={refreshing ? 'animate-spin' : undefined} />{t('themeRetry')}
      </Button>
    </div>
    {failed && <p role="alert" className="text-sm text-destructive">{t('themeSyncFailed')}</p>}
    {report?.incomplete && <p role="alert" className="text-sm text-destructive">{t('nodePartial')}</p>}
    {report && !failed && <ul className="divide-y rounded-md border text-sm">
      {report.nodes.map(node => {
        const theme = node.theme
        const applied = theme && theme.revision === catalog.revision && theme.digest === catalog.active && theme.settingsHash === catalog.settingsHash
        const state = { starting: t('nodeStarting'), draining: t('nodeDraining'), stopped: t('nodeStopped'), lost: t('nodeLost'),
          ready: theme?.error ? t('themeSyncFailed') : applied ? t('themeApplied') : t('themePending') }
        return <li key={node.instanceId} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
          <div className="min-w-0 wrap-anywhere">{node.name} <code className="text-xs text-muted-foreground">{node.instanceId.slice(0, 8)}</code></div>
          {theme && <div className="text-xs text-muted-foreground wrap-anywhere">{theme.id} {theme.version} · r{theme.revision} · {t('themeAssets')} {theme.ready}/{theme.total}
            {theme.generation !== catalog.generation && ' · ' + t('themePending')}
            {' · ' + t('plugins') + ' ' + (theme.pluginRuntime ? theme.pluginAssets?.length ?? 0 : t('notAvailable'))}
            {!theme.profiles && catalog.settingsHash && ' · ' + t('notAvailable')}
          </div>}
          <Badge variant={theme?.error || node.state === 'lost' ? 'destructive' : 'secondary'}>{state[node.state]} {theme?.error}</Badge>
        </li>
      })}
    </ul>}
  </section>
}
