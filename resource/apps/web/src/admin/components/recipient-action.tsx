import { useState, type FormEvent } from 'react'
import { useLatestRequest } from '@gooseforum/runtime'
import type { UserSearchHit, GooseAdminApi } from '@gooseforum/client'
import { Button } from '@gooseforum/ui/components/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@gooseforum/ui/components/dialog'
import { Field, FieldLabel } from '@gooseforum/ui/components/field'
import { Input } from '@gooseforum/ui/components/input'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Textarea } from '@gooseforum/ui/components/textarea'
import { toast } from '@gooseforum/ui/components/sonner'
import { Check, ChevronLeft, ChevronRight, Search } from 'lucide-react'
import { errorMessage } from '../error-message'
import type { BadgeText } from './badge-options'

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'

export function RecipientPager({
  page,
  loading,
  hasNext,
  text,
  onPage,
}: {
  page: number
  loading: boolean
  hasNext: boolean
  text: BadgeText
  onPage(page: number): void
}) {
  return (
    <div className="flex items-center gap-2">
      <Button
        variant="outline"
        size="icon-sm"
        aria-label={text('previous')}
        disabled={loading || page <= 1}
        onClick={() => onPage(page - 1)}
      >
        <ChevronLeft />
      </Button>
      <span>{text('recipientPage', { page })}</span>
      <Button
        variant="outline"
        size="icon-sm"
        aria-label={text('next')}
        disabled={loading || !hasNext}
        onClick={() => onPage(page + 1)}
      >
        <ChevronRight />
      </Button>
    </div>
  )
}

export function RecipientAction({
  target,
  action,
  recipient,
  api,
  text,
  onClose,
  onSaved,
}: {
  target: { kind: 'frame' | 'badge'; code: string; name: string }
  action: 'grant' | 'revoke'
  recipient?: { userId: number; username: string; id?: number }
  api: GooseAdminApi
  text: BadgeText
  onClose(): void
  onSaved(): void | Promise<void>
}) {
  const frame = target.kind === 'frame'
  const label = action === 'grant' ? text(frame ? 'frameGrant' : 'grantBadge') : text(frame ? 'frameRevoke' : 'revokeBadge')
  const [mode, setMode] = useState('forever')
  const [until, setUntil] = useState('')
  const [query, setQuery] = useState('')
  const [users, setUsers] = useState<UserSearchHit[]>([])
  const [selected, setSelected] = useState<UserSearchHit | null>(null)
  const [searched, setSearched] = useState(false)
  const [searching, setSearching] = useState(false)
  const [reason, setReason] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const beginSearch = useLatestRequest()
  async function findUsers() {
    const trimmed = query.trim()
    const isCurrent = beginSearch()
    setUsers([])
    setSelected(null)
    if (!trimmed) {
      setSearched(false)
      return
    }
    setSearching(true)
    setError('')
    try {
      const result = await api.users.lookup({ query: trimmed, limit: 20 })
      if (isCurrent()) {
        setUsers(result)
        setSearched(true)
      }
    } catch (reason) {
      if (isCurrent()) setError(errorMessage(reason, text('loadFailed')))
    } finally {
      if (isCurrent()) setSearching(false)
    }
  }
  async function submit(event: FormEvent) {
    event.preventDefault()
    if (saving) return
    const userId = action === 'revoke' ? recipient?.userId : selected?.id
    if (!userId) {
      setError(text('selectMemberFirst'))
      return
    }
    if (!frame && !reason.trim()) {
      setError(text('badgeReasonRequired'))
      return
    }
    setSaving(true)
    setError('')
    try {
      const code = target.code
      if (frame) {
        if (action === 'revoke') {
          if (!recipient?.id) throw new Error(text('saveFailed'))
          await api.assets.frameGrant({ revokeId: recipient.id, reason: reason.trim() })
        } else {
          const expiry =
            mode === 'frameDays'
              ? new Date(Date.now() + Number(until) * 86400000)
              : mode === 'until'
                ? new Date(until)
                : undefined
          await api.assets.frameGrant({
            code,
            userId: Number(userId),
            reason: reason.trim(),
            expiresAt: expiry?.toISOString(),
          })
        }
        toast.success(text('saved'))
      } else {
        await api.assets.updateBadgeRecipient({ code, userId, action, reason: reason.trim() })
        toast.success(text(action === 'grant' ? 'badgeGranted' : 'badgeRevoked'))
      }
      await onSaved()
      onClose()
    } catch (reason) {
      setError(errorMessage(reason, text('saveFailed')))
    } finally {
      setSaving(false)
    }
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !saving) onClose()
      }}
    >
      <DialogContent
        className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden sm:max-w-lg"
        showCloseButton={!saving}
      >
        <DialogHeader>
          <DialogTitle>{label}</DialogTitle>
          <DialogDescription className="wrap-anywhere">
            {target.name}
            {recipient ? ` · ${recipient.username || `#${recipient.userId}`}` : ''}
          </DialogDescription>
        </DialogHeader>
        <form id="recipient-action" onSubmit={submit} className="-m-1 min-h-0 space-y-4 overflow-y-auto scroll-p-1 p-1">
          {action === 'grant' ? (
            <Field>
              <FieldLabel htmlFor="recipient-user-search">{text('selectMember')}</FieldLabel>
              <div className="flex gap-2">
                <Input
                  id="recipient-user-search"
                  placeholder={text('memberSearchHint')}
                  disabled={saving}
                  value={query}
                  onChange={(event) => {
                    beginSearch()
                    setSearching(false)
                    setQuery(event.target.value)
                    setSelected(null)
                    setSearched(false)
                    setUsers([])
                  }}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter') {
                      event.preventDefault()
                      void findUsers()
                    }
                  }}
                />
                <Button
                  variant="outline"
                  type="button"
                  disabled={saving || searching || !query.trim()}
                  onClick={() => void findUsers()}
                >
                  {searching ? <Spinner /> : <Search />}
                  {text('search')}
                </Button>
              </div>
              {users.length ? (
                <div
                  className="max-h-48 space-y-1 overflow-y-auto rounded-lg border p-1"
                  role="group"
                  aria-label={text('selectMember')}
                >
                  {users.map((user) => (
                    <Button
                      key={user.id}
                      type="button"
                      variant={selected?.id === user.id ? 'secondary' : 'ghost'}
                      className="h-auto w-full justify-start whitespace-normal text-left"
                      aria-pressed={selected?.id === user.id}
                      disabled={saving}
                      onClick={() => setSelected(user)}
                    >
                      <span className="min-w-0 flex-1 break-words">
                        {user.nickname && user.nickname !== user.username ? `${user.nickname} · ` : ''}
                        {user.username} <span className="text-xs text-muted-foreground">#{user.id}</span>
                      </span>
                      {selected?.id === user.id ? <Check /> : null}
                    </Button>
                  ))}
                </div>
              ) : searched && !searching ? (
                <p className="text-xs text-muted-foreground">{text('noMatchingMembers')}</p>
              ) : null}
              {users.length === 20 ? <p className="text-xs text-muted-foreground">{text('refineMemberSearch')}</p> : null}
            </Field>
          ) : (
            <p className="rounded-lg bg-muted p-3 text-sm">{text(frame ? 'frameRevokeHint' : 'revokeBadgeHint')}</p>
          )}
          {frame && action === 'grant' && (
            <Field>
              <FieldLabel htmlFor="frame-duration">{text('frameDuration')}</FieldLabel>
              <div className="flex flex-wrap gap-2">
                <Select
                  disabled={saving}
                  value={mode}
                  onValueChange={(value) => {
                    setMode(value)
                    setUntil('')
                  }}
                >
                  <SelectTrigger id="frame-duration">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {(['forever', 'frameDays', 'until'] as const).map((key) => (
                      <SelectItem key={key} value={key}>
                        {text(key)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {mode !== 'forever' && (
                  <Input
                    required
                    disabled={saving}
                    className="min-w-0 flex-1 basis-40"
                    aria-label={text(mode === 'frameDays' ? 'frameDays' : 'until')}
                    type={mode === 'frameDays' ? 'number' : 'datetime-local'}
                    min={mode === 'frameDays' ? 1 : undefined}
                    max={mode === 'frameDays' ? 36500 : undefined}
                    value={until}
                    onChange={(event) => setUntil(event.target.value)}
                  />
                )}
              </div>
            </Field>
          )}
          <Field>
            <FieldLabel htmlFor="recipient-action-reason">
              {text(action === 'grant' ? 'grantReason' : 'revokeReason')}
            </FieldLabel>
            <Textarea
              id="recipient-action-reason"
              disabled={saving}
              maxLength={255}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
              rows={3}
            />
          </Field>
          {error ? (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          ) : null}
        </form>
        <DialogFooter className="shrink-0 border-t pt-3">
          <Button variant="outline" disabled={saving} onClick={onClose}>
            {text('cancel')}
          </Button>
          <Button
            form="recipient-action"
            type="submit"
            variant={action === 'revoke' ? 'destructive' : 'default'}
            disabled={saving || searching || (frame && action === 'grant' && !selected)}
          >
            {saving ? <Spinner data-icon="inline-start" /> : null}
            {label}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
