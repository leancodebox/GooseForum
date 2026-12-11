import { useEffect, useRef, useState } from 'react'
import { Settings, Upload } from 'lucide-react'
import type { GooseAdminApi, PluginEdit, PluginView, ThemeCatalog, ThemePlugin } from '@gooseforum/client'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Spinner } from '@gooseforum/ui/components/spinner'
import type { createAdminText } from '../i18n'
import { Fields } from './theme-settings'

export function ThemePlugins({ api, theme, t, close, onChange }: {
  api: GooseAdminApi
  theme: ThemeCatalog['packages'][number]
  t: ReturnType<typeof createAdminText>
  close: () => void
  onChange: (catalog: ThemeCatalog) => void
}) {
  const [view, setView] = useState<PluginView>()
  const [edit, setEdit] = useState<PluginEdit>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [invalid, setInvalid] = useState('')
  const file = useRef<HTMLInputElement>(null)
  const { digest } = theme
  const failed = t('loadFailed')
  useEffect(() => {
    let disposed = false
    api.themes.plugins(digest).then(next => {
      if (!disposed) setView(next)
    }).catch(() => { if (!disposed) setError(failed) })
    return () => { disposed = true }
  }, [api, digest, failed])

  const slots = view?.slots ?? []
  const plugins = view?.packages ?? []
  const selected = plugins.find(p => p.digest === edit?.plugin)
  const slot = slots.find(s => s.id === selected?.slot)
  const pending = plugins.filter(p => !slots.some(s => s.id === p.slot && s.contract === p.contract))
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
    if (!edit) return close()
    setEdit(undefined)
    setError('')
  }
  async function submit(archive?: File) {
    if (!view || busy || (!archive && !edit)) return
    setBusy(true)
    setError('')
    setInvalid('')
    try {
      const next = archive ? await api.themes.installPlugin(digest, view.generation, archive) : await api.themes.savePlugin(edit!)
      setView(next)
      setEdit(undefined)
      void api.themes.list().then(onChange).catch(() => setError(t('themeSyncFailed')))
    } catch (cause) {
      const { status, params } = cause as { status?: number; params?: { code?: string; path?: string } }
      const code = params?.code
      if (code === 'pluginTheme' || code === 'pluginSlot' || code === 'pluginContract' || code === 'pluginBusy') setError(t(code))
      else if (status === 409) setError(t('themeConflict'))
      else if (status === 412) setError(t('themePending'))
      else if (archive) setError(t('pluginInvalid'))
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
  return <Dialog open onOpenChange={open => { if (!open) cancel() }}>
    <DialogContent className="flex max-h-[90dvh] min-w-0 flex-col sm:max-w-xl">
      <DialogHeader>
        <DialogTitle className="wrap-anywhere pr-6">{t('plugins')} <Badge variant="secondary">Beta</Badge> · {theme.name} {theme.version}</DialogTitle>
        <DialogDescription>{t('pluginStage')}</DialogDescription>
      </DialogHeader>
      {!view && !error && <Spinner />}
      {view && <fieldset disabled={busy} className="min-w-0 space-y-4 overflow-y-auto p-1 text-sm wrap-anywhere">
        {edit && selected && slot ? <>
          <h3 className="font-semibold">{slot.name} · {selected.name} {selected.version}</h3>
          <label className="flex items-center gap-2">
            <input type="checkbox" className="size-4" checked={edit.enabled} onChange={e => setEdit({ ...edit, enabled: e.target.checked })} />
            {t('pluginEnable')}
          </label>
          {!!slot.fields?.length && <section className="space-y-3 border-t pt-3">
            <h4 className="font-medium">{slot.name}</h4>
            <Fields fields={slot.fields} values={edit.slotValues} prefix="slot." onChange={slotValues => setEdit({ ...edit, slotValues })} invalid={invalid} upload={upload} t={t} />
          </section>}
          {!!selected.fields?.length && <section className="space-y-3 border-t pt-3">
            <h4 className="font-medium">{selected.name}</h4>
            <Fields fields={selected.fields} values={edit.values} onChange={values => setEdit({ ...edit, values })} invalid={invalid} upload={upload} t={t} />
          </section>}
        </> : <>
          {!slots.length && <p className="text-muted-foreground">{t('pluginEmpty')}</p>}
          {slots.map(s => {
            const matches = plugins.filter(p => p.slot === s.id && p.contract === s.contract)
            return <section key={s.id} className="space-y-2">
              <h3 className="font-semibold">{s.name} <code className="text-xs font-normal text-muted-foreground">{s.id} · v{s.contract}</code></h3>
              {!matches.length && <p className="text-muted-foreground">{t('none')}</p>}
              {matches.map(p => <div key={p.digest} className="flex flex-wrap items-center gap-2 border-t py-2">
                <div className="min-w-0 flex-1">{p.name} {p.version}<div className="text-xs text-muted-foreground">{p.id} · <code title={p.digest}>{p.digest.slice(0, 12)}</code></div></div>
                <Badge variant="secondary">{t(view.config.bindings[p.digest]?.enabled ? 'active' : 'disabled')}</Badge>
                <Button size="sm" variant="outline" onClick={() => configure(p)}><Settings />{t('settings')}</Button>
              </div>)}
            </section>
          })}
          {!!pending.length && <section className="space-y-2 border-t pt-3">
            <h3 className="font-semibold">{t('pluginPending')}</h3>
            {pending.map(p => <p key={p.digest}>{p.name} {p.version} · {p.slot} v{p.contract} · {t(slots.some(s => s.id === p.slot) ? 'pluginContract' : 'pluginSlot')}</p>)}
          </section>}
        </>}
      </fieldset>}
      {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
      <DialogFooter className="flex-wrap">
        <Button variant="outline" disabled={busy} onClick={cancel}>{t(edit ? 'cancel' : 'close')}</Button>
        {edit ? <Button disabled={busy} onClick={() => submit()}>{busy && <Spinner />}{t('save')}</Button> :
          !!slots.length && <><input ref={file} type="file" hidden accept=".zip" onChange={e => {
            const archive = e.target.files?.[0]
            e.target.value = ''
            if (archive) void submit(archive)
          }} /><Button disabled={busy} onClick={() => file.current?.click()}>{busy ? <Spinner /> : <Upload />}{t('pluginInstall')}</Button></>}
      </DialogFooter>
    </DialogContent>
  </Dialog>
}
