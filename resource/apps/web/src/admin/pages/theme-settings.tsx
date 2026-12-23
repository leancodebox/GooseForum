import { useConfirmation } from "@gooseforum/ui/components/confirm-dialog"
import { useEffect, useState } from 'react'
import { ArrowDown, ArrowUp, Info, Plus, RotateCcw, Trash2, X } from 'lucide-react'
import type { GooseAdminApi, ThemeCatalog, ThemeField, ThemeProfile, ThemeValues } from '@gooseforum/client'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Input } from '@gooseforum/ui/components/input'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Switch } from '@gooseforum/ui/components/switch'
import type { createAdminText } from '../i18n'

type Text = ReturnType<typeof createAdminText>
type Upload = (file: File, update: (key: string) => void) => void

export function ThemeSettings({ api, catalog, theme, t, close }: {
  api: GooseAdminApi
  catalog: ThemeCatalog
  theme: ThemeCatalog['packages'][number]
  t: Text
  close: (next?: ThemeCatalog) => void
}) {
  const [showHint, setShowHint] = useState(false)
  const [profile, setProfile] = useState<ThemeProfile>()
  const [values, setValues] = useState<ThemeValues>({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [invalid, setInvalid] = useState('')
  const loadFailed = t('loadFailed')
  useEffect(() => {
    let disposed = false
    api.themes.profile(theme.digest).then(data => {
      if (!disposed) { setProfile(data); setValues(data.values) }
    }).catch(() => { if (!disposed) setError(loadFailed) })
    return () => { disposed = true }
  }, [api, theme.digest, loadFailed])
  const dirty = profile && JSON.stringify(values) !== JSON.stringify(profile.values)
  useEffect(() => {
    if (!dirty) return
    function confirmLeave(event: BeforeUnloadEvent) { event.preventDefault() }
    window.addEventListener('beforeunload', confirmLeave)
    return () => window.removeEventListener('beforeunload', confirmLeave)
  }, [dirty])
  const { ask, confirmation } = useConfirmation()
  async function cancel() {
    if (!busy && (!dirty || await ask({ title: t("themeLeave"), cancel: t("cancel"), confirm: t("close"), destructive: true }))) close()
  }
  async function upload(file: File, update: (key: string) => void) {
    setBusy(true)
    setError('')
    try {
      const { objectName } = await api.pages.uploadImage(file)
      if (!objectName) throw new Error()
      update(objectName)
    } catch { setError(t('saveFailed')) } finally { setBusy(false) }
  }
  const stale = profile && catalog.generation > profile.generation
  async function save() {
    if (!profile || busy || stale) return
    setBusy(true)
    setError('')
    setInvalid('')
    try {
      close(await api.themes.saveProfile({
        generation: profile.generation, digest: profile.digest, values,
      }))
    } catch (cause) {
      const { status, params } = cause as { status?: number; params?: { path?: string } }
      const path = params?.path || ''
      setInvalid(path)
      document.getElementById('field-' + path)?.scrollIntoView?.({ block: 'center' })
      setError(t(status === 409 ? 'themeConflict' : status === 412 ? 'themePending' : status === 422 ? 'themeValue' : 'saveFailed'))
    } finally { setBusy(false) }
  }
  return <Dialog open onOpenChange={open => { if (!open) cancel() }}>
    <DialogContent className="flex max-h-[90dvh] min-w-0 flex-col sm:max-w-[460px]">
        {confirmation}
      <DialogHeader>
        <DialogTitle className="relative flex items-center gap-2 pr-6 wrap-anywhere">
          {theme.name} · {t('settings')}
          <button type="button" className="text-muted-foreground" aria-label={t('themePublic')} title={t('themePublic')} aria-expanded={showHint} onClick={() => setShowHint(!showHint)}>
            <Info className="size-4" />
          </button>
        </DialogTitle>
        <DialogDescription className={showHint ? "text-left text-xs" : "sr-only"}>{t('themePublic')}</DialogDescription>
      </DialogHeader>
      {!profile && !error && <Spinner />}
      {profile && <fieldset disabled={busy} className="min-w-0 space-y-3 overflow-y-auto px-3 py-1 -mx-3">
        <Fields fields={profile.fields} values={values} onChange={setValues} invalid={invalid} upload={upload} t={t} />
      </fieldset>}
      {(stale || error) && <p className="text-sm text-destructive" role="alert">{stale ? t('themeConflict') : error}</p>}
      <DialogFooter className="flex-row flex-wrap justify-end">
        <Button variant="ghost" className="mr-auto" disabled={!profile || busy} onClick={() => { setValues({}); setInvalid(''); setError('') }}>
          <RotateCcw />{t('themeReset')}
        </Button>
        <Button variant="outline" disabled={busy} onClick={cancel}>{t('cancel')}</Button>
        <Button disabled={!dirty || busy || stale} onClick={save}>{busy && <Spinner />}{t('save')}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
}

export function Fields({ fields, values, onChange, prefix = '', invalid, upload, t }: {
  fields: ThemeField[]
  values: ThemeValues
  onChange: (values: ThemeValues) => void
  prefix?: string
  invalid: string
  upload: Upload
  t: Text
}) {
  return fields.map(field => {
    const key = field.key
    const path = prefix + key
    const id = 'field-' + path
    const value = Object.hasOwn(values, key) ? values[key] : field.default
    const update = (next: unknown) => onChange({ ...values, [key]: next })
    const text = String(value ?? '')
    const control = 'w-full rounded-md border bg-background p-2 text-sm'
    function input() {
      switch (field.type) {
        case 'number':
          return <Input id={id} type="number" step="any" min={field.min} max={field.max} value={text}
            onChange={e => update(e.target.value === '' ? null : e.target.valueAsNumber)} />
        case 'text':
          return <Input id={id} value={text} onChange={e => update(e.target.value)} />
        case 'textarea':
          return <textarea className={control} rows={3} id={id} value={text} onChange={e => update(e.target.value)} />
        case 'color':
          return <div className="flex items-center gap-3">
            <Input type="color" className="w-14 p-1" id={id} value={text || '#000000'} onChange={e => update(e.target.value)} />
            <code>{text}</code>
          </div>
        case 'select':
          return <select className={control} id={id} value={text} onChange={e => update(e.target.value || null)}>
            <option value="">{t('none')}</option>
            {field.options?.map(o => <option key={o.value} value={o.value}>{o.label}</option>)}
          </select>
        case 'image':
          return <div className="flex items-center gap-2">
            {text && <img src={'/file/img/' + text} className="size-12 rounded object-cover" alt="" />}
            <Input id={id} type="file" accept="image/*" onChange={e => {
              const file = e.target.files?.[0]
              e.target.value = ''
              if (file) upload(file, update)
            }} />
          </div>
        case 'list': {
          const rows = (value ?? []) as ThemeValues[]
          function move(index: number, by: number) {
            const next = [...rows]
            next.splice(index + by, 0, ...next.splice(index, 1))
            update(next)
          }
          return <div className="space-y-3">
            {rows.map((row, i) => <div key={i} className="space-y-3 rounded-md border p-3">
              <div className="flex items-center gap-1">
                <span className="mr-auto text-muted-foreground">#{i + 1}</span>
                <Button variant="ghost" size="icon-sm" title={t('themeUp')} disabled={!i} onClick={() => move(i, -1)}><ArrowUp /></Button>
                <Button variant="ghost" size="icon-sm" title={t('themeDown')} disabled={i === rows.length - 1} onClick={() => move(i, 1)}><ArrowDown /></Button>
                <Button variant="ghost" size="icon-sm" title={t('remove')} onClick={() => update(rows.filter((_, j) => i !== j))}><Trash2 /></Button>
              </div>
              <Fields fields={field.fields || []} values={row} prefix={path + '[' + i + '].'} t={t} invalid={invalid} upload={upload}
                onChange={next => update(rows.map((item, j) => i === j ? next : item))} />
            </div>)}
            <Button id={id} size="sm" variant="outline" disabled={rows.length >= (field.maxItems ?? 50)} onClick={() => update([...rows, {}])}>
              <Plus />{t('create')}
            </Button>
          </div>
        }
      }
    }
    const inline = ['text', 'number', 'select', 'color'].includes(field.type)
    return <div className={inline ? 'grid items-center gap-1.5 text-sm wrap-anywhere sm:grid-cols-[32%_minmax(0,1fr)] sm:gap-x-3' : 'space-y-1.5 text-sm wrap-anywhere'} key={key}>
      <div className="flex items-center justify-between gap-2">
        <label htmlFor={id} className="font-medium">{field.label}{field.required && ' *'}</label>
        {field.type === 'switch' ? <Switch id={id} checked={value === true} onCheckedChange={update} /> :
          !field.required && value != null && (field.default != null || ['image', 'color'].includes(field.type)) &&
          <Button className="text-muted-foreground" variant="ghost" size="icon-sm" title={t('remove')} onClick={() => update(null)}><X /></Button>}
      </div>
      {field.type !== 'switch' && input()}
      {field.description && <p className="col-span-full text-xs text-muted-foreground">{field.description}</p>}
      {invalid === path && <p className="col-span-full text-destructive">{t('themeValue')}</p>}
    </div>
  })
}
