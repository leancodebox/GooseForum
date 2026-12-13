import { useEffect, useState } from 'react'
import type { GooseAdminApi, PackageInspection, ReleasePreview, ThemeCatalog, ThemeCheck } from '@gooseforum/client'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Input } from '@gooseforum/ui/components/input'
import { Spinner } from '@gooseforum/ui/components/spinner'
import type { createAdminText } from '../i18n'
import { About } from './package-about'

type Text = ReturnType<typeof createAdminText>
type Common = { api: GooseAdminApi; t: Text; close: () => void }

export function InstallDialog({ api, t, digest, generation, close, install, existing }: Common & {
  digest?: string
  generation: number
  install: (file: File, digest: string) => Promise<void>
  existing?: (digest: string) => void
}) {
  const [file, setFile] = useState<File>()
  const [info, setInfo] = useState<PackageInspection>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const invalid = t(digest ? 'pluginInvalid' : 'themeInvalid')
  const conflict = t('themeConflict')
  const failed = t('loadFailed')
  useEffect(() => {
    if (!file) return
    let cancelled = false
    api.themes.inspect(file, digest).then(result => {
      if (!cancelled) setInfo(result)
    }).catch(cause => {
      if (cancelled) return
      const status = cause?.status
      setError(status === 409 ? conflict : [400, 413, 422].includes(status) ? invalid : failed)
    })
    return () => { cancelled = true }
  }, [api, digest, file, invalid, conflict, failed])
  const stale = info && info.generation !== generation
  async function submit() {
    if (!file || !info || stale || busy || info.block) return
    setBusy(true)
    try {
      await install(file, info.digest)
      close()
    } catch (cause) {
      setError((cause as { status?: number }).status === 409 ? t('themeConflict') : t('saveFailed'))
      setBusy(false)
    }
  }
  return <Dialog open onOpenChange={open => { if (!open && !busy) close() }}>
    <DialogContent className="max-h-[90dvh] overflow-y-auto">
      <DialogHeader>
        <DialogTitle>{t('pkgCheck')}</DialogTitle>
        <DialogDescription>{t(digest ? 'pluginStage' : 'themeUploadHint')}</DialogDescription>
      </DialogHeader>
      <Input type="file" accept=".zip" aria-label="ZIP" disabled={busy} onChange={event => {
        setFile(event.target.files?.[0]); setInfo(undefined); setError('')
      }} />
      {file && !info && !error && <Spinner />}
      {info && <section className="min-w-0 space-y-2 text-sm wrap-anywhere">
        <h3 className="font-semibold">{info.name} {info.version} · {info.id}</h3>
        <About t={t} info={info.about} />
        {info.theme && <p>{t('siteThemes')}: {info.theme}</p>}
        {!!info.slots?.length && <p>{t('pluginSlots')}: {info.slots.join(', ')} {info.contract && 'v' + info.contract}</p>}
        <code className="block text-xs text-muted-foreground">SHA-256 {info.digest}</code>
        <p className={info.block ? 'text-destructive' : undefined}>{t(info.block ?? info.warning ?? 'pkgReady')}</p>
      </section>}
      {(stale || error) && <p role="alert" className="text-destructive">{stale ? t('themeConflict') : error}</p>}
      <DialogFooter>
        <Button variant="outline" disabled={busy} onClick={close}>{t('cancel')}</Button>
        {info?.block === 'pkgInstalled' && existing && !stale ?
          <Button onClick={() => { close(); existing(info.digest) }}>{t(digest ? 'aboutPlugin' : 'themeDetails')}</Button> :
          <Button disabled={!info || !!info.block || busy || stale} onClick={submit}>
            {busy && <Spinner />}{t(digest ? 'pluginInstall' : 'installTheme')}
          </Button>}
      </DialogFooter>
    </DialogContent>
  </Dialog>
}

function values(snapshot: ReleasePreview, theme: string, t: Text) {
  const result = new Map<string, string>()
  for (const [key, v] of Object.entries(snapshot.settings ?? {})) result.set(key, JSON.stringify(v))
  for (const [id, slot] of Object.entries(snapshot.slots ?? {})) {
    for (const [key, v] of Object.entries(slot.settings ?? {})) result.set(id + '.' + key, JSON.stringify(v))
    for (const plugin of slot.plugins ?? []) {
      const label = theme + ' / ' + id + ' / ' + plugin.id
      result.set(label, t('pluginEnabled') + ' · ' + plugin.version)
      for (const [key, v] of Object.entries(plugin.settings ?? {})) result.set(label + '.' + key, JSON.stringify(v))
    }
  }
  return result
}

export function ChangePreview({ check, catalog, t }: { check: ThemeCheck; catalog: ThemeCatalog; t: Text }) {
  const identity = (item: ReleasePreview) => catalog.packages.find(p => p.digest === item.digest)?.id ?? item.digest
  const before = values(check.before, identity(check.before), t)
  const after = values(check.after, identity(check.after), t)
  const changed = [...new Set([...before.keys(), ...after.keys()])].filter(key => before.get(key) !== after.get(key))
  function title(item: ReleasePreview) {
    const theme = catalog.packages.find(p => p.digest === item.digest)
    return theme ? theme.name + ' ' + theme.version : item.digest === 'default' ? t('builtInTheme') : item.digest
  }
  return <section className="min-w-0 space-y-2 text-sm wrap-anywhere">
    <h3 className="font-medium">{t('pkgSwitch')}</h3>
    <div className="grid grid-cols-2 gap-3">
      <div>{t('pkgBefore')} {!catalog.fallback && '· r' + catalog.revision}<p>{title(check.before)}</p></div>
      <div>{t('pkgAfter')} · r{check.revision}<p>{title(check.after)}</p></div>
    </div>
    {check.before.digest === check.after.digest && changed.length > 0 && <p>{t('pkgRestore')}</p>}
    {changed.map(key => <div key={key} className="border-t pt-2">
      <code className="text-xs text-muted-foreground">{key}</code>
      <div className="grid grid-cols-2 gap-3">
        <span>{before.get(key) ?? t('pkgMissing')}</span>
        <span className="font-medium">{after.get(key) ?? t('pkgMissing')}</span>
      </div>
    </div>)}
    {check.pending && <p role="alert" className="text-destructive">{t('themePending')}</p>}
  </section>
}
