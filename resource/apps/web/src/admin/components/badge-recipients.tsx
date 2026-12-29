import { RecipientAction, RecipientPager } from './recipient-action'
import { useCallback, useEffect, useState } from 'react'
import { useLatestRequest } from '@gooseforum/runtime'
import type { AdminBadge, AdminBadgeRecipient, GooseAdminApi } from '@gooseforum/client'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Input } from '@gooseforum/ui/components/input'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Plus, Search } from 'lucide-react'
import { errorMessage } from '../error-message'
import type { BadgeText } from './badge-options'

export function BadgeRecipients({ badge, api, text, onClose, onChanged }: {
  badge: AdminBadge; api: GooseAdminApi; text: BadgeText; onClose(): void; onChanged(): Promise<void>
}) {
  const [items, setItems] = useState<AdminBadgeRecipient[]>([])
  const [total, setTotal] = useState<number | undefined>(undefined)
  const [hasNext, setHasNext] = useState(false)
  const [page, setPage] = useState(1)
  const [query, setQuery] = useState('')
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [action, setAction] = useState<{ kind: 'grant' | 'revoke'; recipient?: AdminBadgeRecipient } | null>(null)
  const beginRequest = useLatestRequest()
  const pageSize = 20
  const load = useCallback(() => {
    const isCurrent = beginRequest()
    return api.assets.badgeRecipients({ code: badge.code, page, pageSize, search }).then(result => {
      if (!isCurrent()) return
      setError('')
      setItems(result.list || [])
      setTotal(search ? undefined : result.total)
      setHasNext(result.hasNext)
      if (page > 1 && !(result.list || []).length) setPage(page - 1)
    }).catch(reason => {
      if (isCurrent()) setError(errorMessage(reason, text('loadFailed')))
    }).finally(() => { if (isCurrent()) setLoading(false) })
  }, [api, badge.code, beginRequest, page, search, text])
  useEffect(() => { void load() }, [load])
  async function changed() { setLoading(true); await Promise.all([load(), onChanged()]) }

  return <Dialog open onOpenChange={open => { if (!open && !action) onClose() }}><DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden sm:max-w-3xl">
    <DialogHeader className="pr-6"><DialogTitle>{badge.name} · {text('recipients')}</DialogTitle><DialogDescription>{text('badgeRecipientsHint')}</DialogDescription></DialogHeader>
    <div className="flex flex-wrap items-center gap-2"><form className="flex min-w-0 flex-1 gap-2" onSubmit={event => { event.preventDefault(); setLoading(true); if (page === 1 && query.trim() === search) void load(); else { setPage(1); setSearch(query.trim()) } }}><Input aria-label={text('recipientSearch')} placeholder={text('recipientSearch')} value={query} onChange={event => setQuery(event.target.value)} /><Button variant="outline" type="submit" size="icon" aria-label={text('search')}><Search /></Button></form><Button disabled={!badge.isEnabled || badge.grantMode !== 'manual'} onClick={() => setAction({ kind: 'grant' })}><Plus data-icon="inline-start" />{text('grantBadge')}</Button></div>
    {!badge.isEnabled || badge.grantMode !== 'manual' ? <p className="text-xs text-muted-foreground">{text(!badge.isEnabled ? 'disabledGrantHint' : 'automaticGrantHint')}</p> : null}
    <div className="min-h-24 min-w-0 overflow-y-auto rounded-lg border" aria-busy={loading}>
      {loading ? <div className="flex min-h-32 items-center justify-center gap-2 text-sm text-muted-foreground"><Spinner />{text('loading')}</div> : error ? <div role="alert" className="p-4 text-sm text-destructive">{error}<Button variant="outline" className="ml-2" size="sm" onClick={() => { setLoading(true); void load() }}>{text('retry')}</Button></div> : !items.length ? <p className="p-6 text-center text-sm text-muted-foreground">{text(search ? 'noMatchingMembers' : 'noRecipients')}</p> : <div className="divide-y">{items.map(item => <article key={item.userId} className="flex items-start gap-3 p-3">
        <div className="min-w-0 flex-1"><div className="flex flex-wrap items-center gap-x-2 gap-y-1"><a className="break-words text-sm font-medium hover:underline" href={`/u/${item.userId}`} target="_blank" rel="noreferrer">{item.username || `#${item.userId}`}</a><span className="text-xs text-muted-foreground">#{item.userId} · {text(item.source === 'auto' ? 'auto' : item.source === 'migration' ? 'migrationSource' : 'manual')}</span></div><p className="mt-1 break-words text-xs text-muted-foreground">{text('grantedAt')} {formatDate(item.grantedAt)} · {text('grantedBy')} {item.grantedByName || (item.grantedBy ? `#${item.grantedBy}` : text('system'))}</p><p className="mt-1 whitespace-pre-wrap break-words text-sm">{item.reason || text('noGrantReason')}</p></div>
        <Button size="sm" variant="outline" onClick={() => setAction({ kind: 'revoke', recipient: item })}>{text('revokeBadge')}</Button>
      </article>)}</div>}
    </div>
    <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground"><span>{!search && total !== undefined ? text('recipientCount', { count: total }) : null}</span><RecipientPager page={page} loading={loading} hasNext={hasNext} text={text} onPage={next => { setLoading(true); setPage(next) }} /></div>
    {action ? <RecipientAction target={{ kind: 'badge', name: badge.name, code: badge.code }} action={action.kind} recipient={action.recipient} api={api} text={text} onClose={() => setAction(null)} onSaved={changed} /> : null}
  </DialogContent></Dialog>
}

function formatDate(value: string) {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}
