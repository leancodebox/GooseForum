import { useEffect, useState } from 'react'
import { RotateCcw, Trash2, Upload } from 'lucide-react'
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
type Action = { kind: 'install' } | { kind: 'activate' | 'remove' | 'rollback'; theme: Theme }

export default function ThemesPage({ api, locale }: { api: GooseAdminApi; locale: AuthLocale }) {
  const t = createAdminText(locale)
  const [catalog, setCatalog] = useState<Catalog>()
  const [action, setAction] = useState<Action>()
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
        next = await api.themes.change(action.kind, action.theme.digest, catalog.generation)
      }
      document.documentElement.toggleAttribute('data-external-site', !next.fallback && next.active !== 'default')
      setCatalog(next)
      close()
    } catch (cause) {
      const status = (cause as { status?: number }).status
      if (status === 409) setError(t('themeConflict'))
      else if (status === 422 || status === 400 || status === 413) setError(t('themeInvalid'))
      else setError(t('saveFailed'))
    } finally {
      setBusy(false)
    }
  }

  const labels = { install: t('installTheme'), activate: t('activateTheme'), rollback: t('rollbackTheme'), remove: t('remove') }
  const builtin = { id: 'default', name: t('builtInTheme'), version: '', digest: 'default' }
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
              {catalog.fallback && theme === builtin && <Badge variant="secondary">{t('currentTheme')}</Badge>}
              {previous && <Badge variant="secondary">{t('previousTheme')}</Badge>}
            </div>
            <div className="text-xs text-muted-foreground wrap-anywhere">
              {theme.id}{theme.version && <code title={theme.digest}> · SHA-256 {theme.digest.slice(0, 12)}</code>}
            </div>
          </div>
          {!active && <div className="flex items-center gap-2">
            <Button size="sm" variant="outline" onClick={() => setAction({ kind: previous ? 'rollback' : 'activate', theme })}>
              {previous && <RotateCcw />}{previous ? labels.rollback : labels.activate}
            </Button>
            {!previous && !unavailable && theme !== builtin && <Button variant="ghost" size="icon-sm" title={labels.remove}
              aria-label={labels.remove + ' ' + theme.name} onClick={() => setAction({ kind: 'remove', theme })}><Trash2 /></Button>}
          </div>}
        </li>
      })}
    </ul>}
    <Dialog open={!!action} onOpenChange={open => { if (!open && !busy) close() }}>
      {action && <DialogContent>
        <DialogHeader>
          <DialogTitle className="wrap-anywhere">{labels[action.kind]}{action.kind !== 'install' && ' · ' + action.theme.name + ' ' + action.theme.version}</DialogTitle>
          <DialogDescription>{action.kind === 'install' ? t('themeUploadHint') : action.kind === 'remove' ? t('removeThemeHint') : t('themeSwitchHint')}</DialogDescription>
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
