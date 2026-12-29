import { useEffect, useState, useRef } from 'react'
import type { AdminFrameRecipient, AdminFrameRecipientPage, AvatarFrame, GooseAdminApi } from '@gooseforum/client'
import { Avatar, AvatarFallback, AvatarImage } from '@gooseforum/ui/components/avatar'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Input } from '@gooseforum/ui/components/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@gooseforum/ui/components/tabs'
import { avatarInitial } from '@gooseforum/ui/lib/avatar-initial'
import { Plus, Search } from 'lucide-react'
import { errorMessage } from '../error-message'
import type { BadgeText } from './badge-options'
import { RecipientAction, RecipientPager } from './recipient-action'

export function FrameRecipients({
  api,
  text,
  frame,
  title,
  close,
}: {
  api: GooseAdminApi
  text: BadgeText
  frame: AvatarFrame
  title: string
  close(): void
}) {
  const [query, setQuery] = useState('')
  const [filters, setFilters] = useState({ page: 1, history: false, duration: 'all', search: '' })
  const [result, setResult] = useState<AdminFrameRecipientPage>()
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [action, setAction] = useState<'grant' | AdminFrameRecipient>()
  const resetScroll = useRef(false)
  const list = useRef<HTMLDivElement>(null)
  const { page, history, duration, search } = filters
  function change(patch: Partial<typeof filters>) {
    resetScroll.current = patch.page !== undefined
    setLoading(true)
    setError('')
    setFilters((prev) => ({ ...prev, ...patch }))
  }
  useEffect(() => {
    let cancelled = false
    let refresh: number | undefined
    api.assets
      .frameRecipients({ code: frame.code, ...filters })
      .then((data) => {
        if (cancelled) return
        if (!data.list.length && filters.page > 1) {
          setFilters({ ...filters, page: Math.max(1, Math.min(filters.page - 1, Math.ceil(data.total / data.size))) })
          return
        }
        // Use the same clock as the server's active-grant query.
        const asOf = Date.parse(data.asOf)
        const expiry = Math.min(...data.list
          .filter(row => row.expiresAt && !row.revokedAt)
          .map(row => Date.parse(row.expiresAt!))
          .filter(time => time > asOf))
        if (Number.isFinite(expiry)) {
          refresh = window.setTimeout(() => {
            resetScroll.current = false
            setLoading(true)
            setFilters(prev => ({ ...prev }))
          }, Math.min(2_147_483_647, expiry - asOf + 1))
        }
        setResult(data)
        setLoading(false)
        if (resetScroll.current && list.current) list.current.scrollTop = 0
      })
      .catch((reason) => {
        if (!cancelled) {
          setError(errorMessage(reason, text('loadFailed')))
          setLoading(false)
        }
      })
    return () => {
      cancelled = true
      window.clearTimeout(refresh)
    }
  }, [api, filters, frame.code, text])

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !action) close()
      }}
    >
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col gap-3 overflow-y-auto sm:max-w-3xl">
        <DialogHeader className="pr-6">
          <DialogTitle className="wrap-anywhere">
            {title} · {text('recipients')}
          </DialogTitle>
        </DialogHeader>
        <Tabs
          value={history ? 'history' : 'holders'}
          onValueChange={(value) => change({ history: value === 'history', page: 1 })}
          className="min-h-0 gap-3"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <TabsList
              className="max-w-full group-data-horizontal/tabs:h-auto [&_button]:h-auto [&_button]:flex-initial [&_button]:whitespace-normal"
              aria-label={text('recipients')}
            >
              <TabsTrigger value="holders">{text('frameHolders')}</TabsTrigger>
              <TabsTrigger value="history">{text('frameHistory')}</TabsTrigger>
            </TabsList>
            <Button size="sm" disabled={!frame.enabled} onClick={() => setAction('grant')}>
              <Plus />
              {text('frameGrant')}
            </Button>
          </div>
          <div className="flex flex-wrap gap-2">
            <form
              className="flex min-w-0 flex-1 basis-48 gap-2"
              onSubmit={(event) => {
                event.preventDefault()
                change({ page: 1, search: query.trim() })
              }}
            >
              <Input
                type="search"
                maxLength={64}
                aria-label={text('frameSearch')}
                placeholder={text('frameSearch')}
                className="text-ellipsis"
                value={query}
                onChange={(event) => {
                  setQuery(event.target.value)
                  if (!event.target.value && search) change({ page: 1, search: '' })
                }}
              />
              <Button variant="outline" size="icon" aria-label={text('search')}>
                <Search />
              </Button>
            </form>
            <Select value={duration} onValueChange={(value) => change({ duration: value, page: 1 })}>
              <SelectTrigger aria-label={text('frameDuration')}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{text('frameAllDurations')}</SelectItem>
                <SelectItem value="forever">{text('forever')}</SelectItem>
                <SelectItem value="limited">{text('frameLimited')}</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <TabsContent
            value={history ? 'history' : 'holders'}
            ref={list}
            aria-busy={loading}
            className="relative min-h-24 flex-auto overflow-y-auto rounded-lg border"
          >
            {loading && (
              <div className="sticky top-0 z-10 grid h-0 place-items-center [&>svg]:mt-8">
                <Spinner aria-label={text('loading')} />
              </div>
            )}
            {error ? (
              <div role="alert" className="p-4 text-destructive">
                {error}{' '}
                <Button variant="outline" size="sm" onClick={() => change({})}>
                  {text('retry')}
                </Button>
              </div>
            ) : result?.list.length ? (
              <div inert={loading} className={loading ? 'divide-y opacity-25' : 'divide-y'}>
                {result.list.map((row) => (
                  <FrameRow key={row.id} row={row} asOf={result.asOf} text={text} history={history} revoke={() => setAction(row)} />
                ))}
              </div>
            ) : (
              !loading && (
                <p className="p-6 text-center text-muted-foreground">
                  {text(search || history || duration !== 'all' ? 'noMatchingMembers' : 'noRecipients')}
                </p>
              )
            )}
          </TabsContent>
        </Tabs>
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
          <span>
            {result &&
              !loading &&
              !error &&
              (history ? text('frameRecords', { count: result.total }) : text('recipientCount', { count: result.total }))}
          </span>
          <RecipientPager
            page={page}
            text={text}
            loading={loading}
            hasNext={!!result && !error && page * result.size < result.total}
            onPage={(page) => change({ page })}
          />
        </div>
        {action && (
          <RecipientAction
            target={{ kind: 'frame', code: frame.code, name: title }}
            api={api}
            text={text}
            action={action === 'grant' ? 'grant' : 'revoke'}
            recipient={action === 'grant' ? undefined : action}
            onClose={() => setAction(undefined)}
            onSaved={() => {
              if (action === 'grant') {
                setQuery('')
                change({ page: 1, history: false, duration: 'all', search: '' })
              } else change({})
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function FrameRow({
  row,
  asOf,
  text,
  history,
  revoke,
}: {
  row: AdminFrameRecipient
  asOf: string
  text: BadgeText
  history: boolean
  revoke(): void
}) {
  const expired = row.expiresAt && Date.parse(row.expiresAt) <= Date.parse(asOf)
  const active = !row.revokedAt && !expired
  const date = (value: string) => new Date(value).toLocaleString()
  return (
    <article className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 px-3 py-2.5">
      <Avatar>
        <AvatarImage src={row.avatarUrl} alt="" />
        <AvatarFallback>{avatarInitial(row.username || String(row.userId))}</AvatarFallback>
      </Avatar>
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 wrap-anywhere">
        <div className="flex flex-wrap items-center gap-2">
          {row.username && (
            <a className="font-medium hover:underline" target="_blank" rel="noreferrer" href={`/u/${row.userId}`}>
              {row.username}
            </a>
          )}
          <span className="text-xs text-muted-foreground">#{row.userId}</span>
          {history && (
            <Badge variant={active ? 'secondary' : 'outline'}>
              {text(row.revokedAt ? 'frameRevoked' : expired ? 'frameExpired' : 'active')}
            </Badge>
          )}
        </div>
        <p className="text-xs sm:ml-auto">{row.expiresAt ? text('until') + ' ' + date(row.expiresAt) : text('forever')}</p>
      </div>
      {active && (
        <Button size="sm" variant="outline" onClick={revoke}>
          {text('frameRevoke')}
        </Button>
      )}
      <div className="col-span-3 row-start-2 space-y-1 wrap-anywhere sm:col-span-2 sm:col-start-2">
        <p className="text-xs text-muted-foreground">
          {text('grantedAt')} {date(row.grantedAt)} · {text('grantedBy')} {row.grantedByName || '#' + row.grantedBy}
        </p>
        {history && row.reason && (
          <p className="text-xs">
            {text('grantReason')} · {row.reason}
          </p>
        )}
        {row.revokedAt && (
          <p className="text-xs text-muted-foreground">
            {text('frameRevoked')} #{row.revokedBy} · {date(row.revokedAt)}
          </p>
        )}
        {row.revokeReason && (
          <p className="text-xs">
            {text('revokeReason')} · {row.revokeReason}
          </p>
        )}
      </div>
    </article>
  )
}
