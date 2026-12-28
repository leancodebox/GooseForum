import { useEffect, useId, useState, type FormEvent } from 'react'
import type {
  GooseAdminApi,
  ImageUploadMode,
  StorageConnection,
  StorageDriver,
  StorageLocation,
  StorageOverview,
  StoragePurpose,
  StorageSecret,
} from '@gooseforum/client'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@gooseforum/ui/components/tooltip'
import { Badge } from '@gooseforum/ui/components/badge'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
  DialogTrigger,
  DialogDescription,
  DialogClose,
} from '@gooseforum/ui/components/dialog'
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectGroup,
  SelectItem,
} from '@gooseforum/ui/components/select'
import {
  Field,
  FieldLabel,
  FieldDescription,
  FieldError,
  FieldSet,
  FieldLegend,
} from '@gooseforum/ui/components/field'
import {
  Item,
  ItemMedia,
  ItemContent,
  ItemTitle,
  ItemDescription,
  ItemActions,
} from '@gooseforum/ui/components/item'
import { Empty, EmptyHeader, EmptyTitle } from '@gooseforum/ui/components/empty'
import { Switch } from '@gooseforum/ui/components/switch'
import { toast } from '@gooseforum/ui/components/sonner'
import { Plus, ImageIcon, Paperclip, HardDrive, Pencil } from 'lucide-react'
import { Button } from '@gooseforum/ui/components/button'
import { Input } from '@gooseforum/ui/components/input'
import { AdminPage } from '../components/admin-page'
import type { AdminTextKey } from '../i18n'
import { useAdminPageReady } from '../page-ready'

type Text = (k: AdminTextKey) => string
const purposes = ['image', 'attachment'] as const
const title = (p: StoragePurpose) => (p === 'image' ? 'imageTarget' : 'attachmentTarget')
function imageUploadMode(connection: StorageConnection): ImageUploadMode {
  return connection.uploadMode ?? (connection.location.proxyUpload ? 'proxy' : 'direct')
}

function driverName(driver: StorageDriver) {
  return driver === 's3' ? 'S3' : 'OpenList'
}
function connectionLabel(c: StorageConnection) {
  return c.name + ' · ' + driverName(c.driver)
}
function Choice({
  label,
  hint,
  value,
  options,
  disabled,
  onChange,
}: {
  label: string
  hint?: string
  value: string
  options: { id: string; label: string }[]
  disabled?: boolean
  onChange: (id: string) => void
}) {
  const id = useId()
  const [hintOpen, setHintOpen] = useState(false)
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="relative">
        <Select disabled={disabled} value={value} onValueChange={onChange}>
          <SelectTrigger id={id} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectGroup>
              {options.map((o) => (
                <SelectItem key={o.id} value={o.id}>
                  {o.label}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        {hint && disabled && (
          <TooltipProvider>
            <Tooltip open={hintOpen} onOpenChange={setHintOpen}>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label={label}
                  className="absolute inset-0 cursor-help rounded-md focus-visible:ring-2 focus-visible:ring-ring"
                  onClick={(event) => {
                    event.preventDefault()
                    setHintOpen(true)
                  }}
                />
              </TooltipTrigger>
              <TooltipContent sideOffset={4}>{hint}</TooltipContent>
            </Tooltip>
          </TooltipProvider>
        )}
      </div>
    </Field>
  )
}
export function StoragePage({ api, text }: { api: GooseAdminApi; text: Text }) {
  const [data, setData] = useState<StorageOverview>()
  const [error, setError] = useState('')

  const [busy, setBusy] = useState(false)
  const [editing, setEditing] = useState<string>()
  useAdminPageReady(!data && !error, data ? undefined : error)
  useEffect(() => {
    let live = true
    api.storage
      .overview()
      .then((v) => {
        if (live) setData(v)
      })
      .catch((e) => {
        if (live) setError(String(e))
      })
    return () => {
      live = false
    }
  }, [api])
  async function run(action: () => Promise<unknown>, success: AdminTextKey = 'storageSuccess') {
    setBusy(true)
    setError('')

    try {
      await action()
      setData(await api.storage.overview())
      setEditing(undefined)
      toast.success(text(success))
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
      const saved = e && typeof e === 'object' && 'messageCode' in e &&
        (e.messageCode === 'admin.config.publishFailed' || e.messageCode === 'admin.config.refreshFailed')
      if (saved || (e && typeof e === 'object' && 'status' in e && e.status === 409)) {
        setEditing(undefined)
        try {
          setData(await api.storage.overview())
        } catch {
          setData(undefined)
        }
      }
    } finally {
      setBusy(false)
    }
  }
  function testConnection(connection: StorageConnection) {
    const direct = connection.driver === 's3' && connection.purpose === 'image' && imageUploadMode(connection) === 'direct'
    return run(async () => {
      const passed = await api.storage.test(connection.id, direct)
      if (!passed) throw new Error(text('directProbeFailed'))
    }, direct ? 'directProbePassed' : 'storageSuccess')
  }
  const open = (id: string) => {
    setError('')
    setEditing(id)
  }
  const close = () => {
    if (!busy) {
      setEditing(undefined)
      setError('')
    }
  }
  return (
    <AdminPage spacing="relaxed">
      <header className="border-b pb-3">
        <h1 className="text-lg font-semibold">{text('fileStorage')}</h1>
      </header>
      {!editing && <FieldError>{error}</FieldError>}
      {data ? (
        <>
          <section aria-labelledby="current-storage" className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 id="current-storage" className="font-semibold">
                {text('storageCurrent')}
              </h2>
              <Button size="sm" variant="outline" disabled={busy} onClick={() => open('targets')}>
                <Pencil />
                {text('storageChange')}
              </Button>
            </div>
            <div className="grid grid-cols-2 gap-3">
              {purposes.map((p) => {
                const id = p === 'image' ? data.imageConnectionId : data.attachmentConnectionId
                const c = data.connections.find((row) => row.id === id)
                const Icon = p === 'image' ? ImageIcon : Paperclip
                return (
                  <Item variant="outline" key={p}>
                    <ItemMedia variant="icon">
                      <Icon />
                    </ItemMedia>
                    <ItemContent className="min-w-0">
                      <ItemDescription>{text(title(p))}</ItemDescription>
                      <ItemTitle className="break-all">
                        {id === 'database' ? text('storageDatabase') : c ? connectionLabel(c) : id}
                      </ItemTitle>
                    </ItemContent>
                  </Item>
                )
              })}
            </div>
          </section>
          <section aria-labelledby="storage-connections" className="mt-2 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <h2 id="storage-connections" className="font-semibold">
                {text('connection')}
              </h2>
              <Button size="sm" disabled={busy} onClick={() => open('new')}>
                <Plus />
                {text('addConnection')}
              </Button>
            </div>
            {data.connections.length === 0 ? (
              <Empty className="border border-dashed">
                <EmptyHeader>
                  <EmptyTitle>{text('storageNoConnections')}</EmptyTitle>
                </EmptyHeader>
              </Empty>
            ) : (
              <div className="divide-y rounded-lg border">
                {data.connections.map((c) => {
                  const active = c.id === data.imageConnectionId || c.id === data.attachmentConnectionId
                  return (
                    <Item key={c.id} className="rounded-none">
                      <ItemMedia variant="icon">
                        <HardDrive />
                      </ItemMedia>
                      <ItemContent className="min-w-0">
                        <ItemTitle className="flex-wrap break-all">
                          {c.name}
                          {active && <Badge>{text('storageInUse')}</Badge>}
                          {c.archived && <Badge variant="secondary">{text('archivedConnection')}</Badge>}
                        </ItemTitle>
                        <ItemDescription className="line-clamp-none break-all">
                          {[
                            driverName(c.driver),
                            text(title(c.purpose)),
                            c.purpose === 'image' && c.driver === 's3' && text(imageUploadMode(c) === 'direct' ? 'directUpload' : 'proxyUpload'),
                            c.location.endpoint || c.location.baseUrl,
                            c.location.bucket || c.location.dir,
                          ]
                            .filter(Boolean)
                            .join(' · ')}
                        </ItemDescription>
                      </ItemContent>
                      <ItemActions className="w-full flex-wrap sm:w-auto">
                        <Button size="sm" variant="outline" disabled={busy} onClick={() => open(c.id)}>
                          {text('edit')}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={busy}
                          onClick={() => void testConnection(c)}
                        >
                          {text('testConnection')}
                        </Button>
                        {c.archived ? (
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={busy}
                            onClick={() => void run(() => api.storage.restore(c.id, data.revision))}
                          >
                            {text('restoreConnection')}
                          </Button>
                        ) : (
                          !active && (
                            <Dialog>
                              <DialogTrigger asChild>
                                <Button size="sm" variant="ghost" disabled={busy}>
                                  {text('archiveConnection')}
                                </Button>
                              </DialogTrigger>
                              <DialogContent showCloseButton={false}>
                                <DialogHeader>
                                  <DialogTitle className="break-words">
                                    {text('confirmStorageArchive')} · {c.name}
                                  </DialogTitle>
                                  <DialogDescription>{text('storageArchiveHint')}</DialogDescription>
                                </DialogHeader>
                                <DialogFooter>
                                  <DialogClose asChild>
                                    <Button variant="outline">{text('cancel')}</Button>
                                  </DialogClose>
                                  <DialogClose asChild>
                                    <Button
                                      disabled={busy}
                                      onClick={() => void run(() => api.storage.archive(c.id, data.revision))}
                                    >
                                      {text('confirmStorageArchive')}
                                    </Button>
                                  </DialogClose>
                                </DialogFooter>
                              </DialogContent>
                            </Dialog>
                          )
                        )}
                      </ItemActions>
                    </Item>
                  )
                })}
              </div>
            )}
          </section>
          <Dialog
            open={!!editing}
            onOpenChange={(v) => {
              if (!v) close()
            }}
          >
            {editing && (
              <DialogContent
                aria-describedby={undefined}
                showCloseButton={!busy}
                className={
                  editing === 'targets'
                    ? 'max-h-[90dvh] overflow-y-auto sm:max-w-lg'
                    : 'flex max-h-[calc(100dvh-1.5rem)] flex-col gap-3 sm:max-w-2xl'
                }
              >
                <DialogHeader>
                  <DialogTitle>
                    {text(editing === 'targets' ? 'storageChange' : editing === 'new' ? 'addConnection' : 'edit')}
                    {editing !== 'targets' &&
                      editing !== 'new' &&
                      ' · ' + data.connections.find((c) => c.id === editing)?.name}
                  </DialogTitle>
                </DialogHeader>
                {editing === 'targets' ? (
                  <TargetForm
                    data={data}
                    text={text}
                    busy={busy}
                    save={(image, attachment) =>
                      run(() =>
                        api.storage.select({
                          revision: data.revision,
                          imageConnectionId: image,
                          attachmentConnectionId: attachment,
                        }),
                      )
                    }
                  />
                ) : (
                  <ConnectionForm
                    key={editing}
                    existing={data.connections.find((c) => c.id === editing)}
                    text={text}
                    save={(id, input) => run(() => api.storage.save(id, { ...input, revision: data.revision }))}
                  />
                )}
                <FieldError>{error}</FieldError>
                <DialogFooter className="shrink-0 flex-row justify-end">
                  <Button disabled={busy} variant="outline" onClick={close}>
                    {text('cancel')}
                  </Button>
                  <Button form="storage-form" type="submit" disabled={busy}>
                    {text(busy ? 'saving' : 'save')}
                  </Button>
                </DialogFooter>
              </DialogContent>
            )}
          </Dialog>
        </>
      ) : (
        !error && <Empty>{text('loading')}</Empty>
      )}
    </AdminPage>
  )
}

function TargetForm({
  data,
  text,
  busy,
  save,
}: {
  data: StorageOverview
  text: Text
  busy: boolean
  save: (image: string, attachment: string) => Promise<void>
}) {
  const [selection, setSelection] = useState({
    image: data.imageConnectionId,
    attachment: data.attachmentConnectionId,
  })
  return (
    <form
      id="storage-form"
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        void save(selection.image, selection.attachment)
      }}
    >
      {purposes.map((p) => (
        <Choice
          key={p}
          label={text(title(p))}
          value={selection[p]}
          disabled={busy}
          onChange={(id) => setSelection((prev) => ({ ...prev, [p]: id }))}
          options={[
            { id: 'database', label: text('storageDatabase') },
            ...data.connections
              .filter((c) => c.purpose === p && !c.archived && (c.configured.accessKey || c.configured.username))
              .map((c) => ({ id: c.id, label: connectionLabel(c) })),
          ]}
        />
      ))}
    </form>
  )
}

type SaveInput = Omit<Parameters<GooseAdminApi['storage']['save']>[1], 'revision'>
function ConnectionForm({
  existing,
  text,
  save,
}: {
  existing?: StorageConnection
  text: Text
  save: (id: string | undefined, input: SaveInput) => Promise<void>
}) {
  const [driver, setDriver] = useState<StorageDriver>(existing?.driver || 's3')
  const [purpose, setPurpose] = useState<StoragePurpose>(existing?.purpose || 'image')
  const [uploadMode, setUploadMode] = useState<ImageUploadMode>(existing ? imageUploadMode(existing) : 'proxy')
  const mutable = !existing || (existing.id === 'legacy-s3' && !existing.configured.accessKey)
  const s3 = driver === 's3'
  const keys: StorageSecret[] = s3 ? ['accessKey', 'secretKey', 'sessionToken'] : ['username', 'password']
  const fields: ('endpoint' | 'bucket' | 'publicUrl' | 'baseUrl' | 'dir')[] = s3
    ? ['endpoint', 'bucket', ...(purpose === 'image' ? ['publicUrl' as const] : [])]
    : ['baseUrl', 'dir']
  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const val = (k: string) => {
      const value = data.get(k)
      return typeof value === 'string' ? value : ''
    }
    const location: StorageLocation = {
      ...Object.fromEntries(fields.map((k) => [k, val(k)])),
      region: val('region'),
      secure: data.has('secure'),
      pathStyle: data.has('pathStyle'),
    }
    void save(existing?.id, {
      name: val('name'),
      ...(!existing && { driver, purpose }),
      ...(mutable && { location }),
      ...(s3 && { region: val('region') }),
      ...(s3 && purpose === 'image' && { uploadMode }),
      credentials: Object.fromEntries(keys.map((k) => [k, val(k)])),
      clearSessionToken: data.has('clearSessionToken'),
    })
  }
  const labels = {
    endpoint: 'Endpoint',
    bucket: 'Bucket',
    publicUrl: text('storagePublicUrl'),
    baseUrl: text('storageServiceUrl'),
    dir: text('storageDirectory'),
    accessKey: 'Access Key ID',
    secretKey: 'Secret Access Key',
    sessionToken: 'Session Token',
    username: text('storageUsername'),
    password: text('storagePassword'),
  }
  return (
    <form
      id="storage-form"
      onSubmit={submit}
      className="grid min-h-0 gap-3 overflow-y-auto overscroll-contain px-1 py-1 [&_[data-slot=field]]:min-w-0 [&_[data-slot=field]]:gap-1"
    >
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
        <Field className="col-span-2 sm:col-span-1">
          <FieldLabel htmlFor="storage-name">{text('connectionName')}</FieldLabel>
          <Input id="storage-name" name="name" defaultValue={existing?.name} required maxLength={128} />
        </Field>
        <Choice
          label={text('storageDriver')}
          value={driver}
          disabled={!!existing}
          options={[
            { id: 's3', label: 'S3' },
            { id: 'openlist', label: 'OpenList' },
          ]}
          onChange={(v) => {
            setDriver(v as StorageDriver)
            if (v === 'openlist') setPurpose('attachment')
          }}
        />
        <Choice
          label={text('storagePurpose')}
          hint={driver === 'openlist' ? text('openListAttachmentOnly') : undefined}
          value={purpose}
          disabled={!!existing || !s3}
          options={purposes.map((p) => ({ id: p, label: text(title(p)) }))}
          onChange={(v) => setPurpose(v as StoragePurpose)}
        />
      </div>
      {purpose === 'attachment' && <FieldDescription>{text('privateLocation')}</FieldDescription>}
      <div className="grid grid-cols-2 gap-3">
        {fields.map((k) => (
          <Field key={k}>
            <FieldLabel htmlFor={k}>{labels[k]}</FieldLabel>
            <Input
              id={k}
              name={k}
              required={k !== 'publicUrl'}
              disabled={!mutable}
              defaultValue={existing?.location[k]}
            />
          </Field>
        ))}
        {s3 && (
          <Field>
            <FieldLabel htmlFor="region">Region</FieldLabel>
            <Input id="region" name="region" defaultValue={existing?.location.region} />
          </Field>
        )}
      </div>
      {s3 && (
        <div className="grid grid-cols-2 gap-3">
          {(['secure', 'pathStyle'] as const).map((k) => (
            <Field orientation="horizontal" key={k}>
              <Switch
                id={k}
                name={k}
                disabled={!mutable}
                defaultChecked={existing?.location[k] ?? k === 'secure'}
              />
              <FieldLabel htmlFor={k}>{k === 'secure' ? 'HTTPS' : 'Path-style'}</FieldLabel>
            </Field>
          ))}
          {purpose === 'image' && (
            <div className="col-span-2 grid gap-1.5">
              <Choice
                label={text('uploadMode')}
                value={uploadMode}
                options={[
                  { id: 'proxy', label: text('proxyUpload') },
                  { id: 'direct', label: text('directUpload') },
                ]}
                onChange={(value) => setUploadMode(value as ImageUploadMode)}
              />
              <FieldDescription>{text(uploadMode === 'proxy' ? 'proxyUploadHint' : 'directUploadHint')}</FieldDescription>
            </div>
          )}
        </div>
      )}
      <FieldSet className="min-w-0 gap-2">
        <FieldLegend variant="label" className="w-full border-b pb-2">
          {text('storageCredentials')}
        </FieldLegend>
        <div className={s3 ? 'grid grid-cols-2 gap-3 sm:grid-cols-3' : 'grid grid-cols-2 gap-3'}>
          {keys.map((k) => (
            <Field key={k} className={k === 'sessionToken' ? 'col-span-2 sm:col-span-1' : undefined}>
              <FieldLabel htmlFor={k}>{labels[k]}</FieldLabel>
              <Input
                id={k}
                name={k}
                type="password"
                autoComplete="new-password"
                required={k !== 'sessionToken' && !existing?.configured[k]}
                placeholder={existing?.configured[k] ? text('retainSecret') : ''}
              />
            </Field>
          ))}
        </div>
        {existing?.configured.sessionToken && (
          <Field orientation="horizontal">
            <Switch name="clearSessionToken" id="clear-session-token" />
            <FieldLabel htmlFor="clear-session-token">{text('clearToken')}</FieldLabel>
          </Field>
        )}
      </FieldSet>
    </form>
  )
}
