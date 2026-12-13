import { useAdminPageReady } from '../page-ready'
import { avatarInitial } from "@gooseforum/ui/lib/avatar-initial";
import { errorMessage } from '../error-message'
import { AdminPage } from '../components/admin-page'
import { NavigationIconField } from '../components/navigation-icon-field'
import { CategoryIcon, categoryIconName, encodeCategoryIcon } from '@gooseforum/ui/components/category-icon'
import { ColorPicker } from '@gooseforum/ui/components/color-picker'
import { useLatestRequest } from '@gooseforum/runtime'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { AccessControlOverview, AdminCategory, AdminCategoryModerator, UserSearchHit, GooseAdminApi } from '@gooseforum/client'
import { Alert, AlertDescription, AlertTitle } from '@gooseforum/ui/components/alert'
import { Avatar, AvatarFallback, AvatarImage } from '@gooseforum/ui/components/avatar'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { Field, FieldDescription, FieldError, FieldLabel } from '@gooseforum/ui/components/field'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@gooseforum/ui/components/empty'
import { Input } from '@gooseforum/ui/components/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from '@gooseforum/ui/components/sheet'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@gooseforum/ui/components/table'
import { AlertTriangle, LoaderCircle, LockKeyhole, Pencil, Plus, Search, Shield, Trash2, UserPlus, Users } from 'lucide-react'
import { toast } from '@gooseforum/ui/components/sonner'
import { AdminPermission, hasAdminPermission } from '../access'
import type { AdminTextKey } from '../i18n'
import type { SettingsTextKey } from '../settings-i18n'

import { accessGroupName, type AccessGroupTextKey } from '../access-groups-i18n'

type GroupText = (key: AccessGroupTextKey) => string
type Text = (key: AdminTextKey) => string
type SettingsText = (key: SettingsTextKey) => string

interface CategoriesManagementPageProps {
  api: GooseAdminApi
  permissions: number[]
  text: Text
  settingsText: SettingsText
  groupText: GroupText
}

const emptyCategory: AdminCategory = { id: 0, categoryType: 0, category: '', desc: '', icon: '', color: '#3b82f6', slug: '', sort: 0 }

export function CategoriesManagementPage({ api, permissions, text, settingsText, groupText }: CategoriesManagementPageProps) {
  const canManageCategories = hasAdminPermission(permissions, AdminPermission.TopicsManager)
  const canManageAccess = hasAdminPermission(permissions, AdminPermission.RoleManager)
  const [categories, setCategories] = useState<AdminCategory[]>([])
  const [overview, setOverview] = useState<AccessControlOverview>({ groups: [], categories: [] })
  const [globalModerators, setGlobalModerators] = useState<AdminCategoryModerator[]>([])
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  useAdminPageReady(loading, error)
  const [deleteTarget, setDeleteTarget] = useState<AdminCategory | null>(null)
  const [editor, setEditor] = useState<AdminCategory | null>(null)
  const [moderatorCategory, setModeratorCategory] = useState<AdminCategory | null>(null)
  const [accessCategory, setAccessCategory] = useState<AdminCategory | null>(null)
  const [globalOpen, setGlobalOpen] = useState(false)

  const beginRequest = useLatestRequest();
  const load = useCallback(async () => {
    const isCurrent = beginRequest();
    setLoading(true)
    setError('')
    try {
      const [categoryResult, accessResult, moderatorResult] = await Promise.all([
        canManageCategories ? api.categories.list() : Promise.resolve([]),
        canManageAccess ? api.categories.access() : Promise.resolve({ groups: [], categories: [] }),
        canManageCategories ? api.moderators.list() : Promise.resolve([]),
      ])
      const accessOnlyCategories = accessResult.categories.map((item) => ({
        id: item.id, category: item.name, color: item.color,
      }))
      if (!isCurrent()) return;
      setCategories(canManageCategories ? categoryResult : accessOnlyCategories)
      setOverview(accessResult)
      setGlobalModerators(moderatorResult)
    } catch (reason) {
      if (!isCurrent()) return;
      setError(errorMessage(reason, text('loadFailed')))
    } finally {
      if (isCurrent()) setLoading(false)
    }
  }, [beginRequest, api, canManageAccess, canManageCategories, text])

  useEffect(() => { void load() }, [load])
  useEffect(() => {
    if (!moderatorCategory) return
    const current = categories.find((item) => item.id === moderatorCategory.id)
    if (current && current !== moderatorCategory) setModeratorCategory(current)
  }, [categories, moderatorCategory])

  const filteredCategories = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase()
    if (!needle) return categories
    return categories.filter((item) => [item.category, item.slug, item.desc]
      .some((value) => value?.toLocaleLowerCase().includes(needle)))
  }, [categories, query])

  async function deleteCategory(category: AdminCategory) {
    await api.categories.delete(category.id)
    setDeleteTarget(null)
    toast.success(text('categoryDeleted'))
    await load()
  }

  return (
    <AdminPage>
      <header className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-semibold tracking-tight">{text('categories')}</h2>
            <Badge variant="outline">{categories.length}</Badge>
          </div>
          <p className="text-xs text-muted-foreground">{text('manageHint')}</p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <div className="relative min-w-44 flex-1 sm:w-52 sm:flex-none">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={text('search')} className="h-7 pl-8 text-xs" />
          </div>
          {canManageCategories && (
            <Button variant="outline" size="sm" onClick={() => setGlobalOpen(true)}>
              <Users data-icon="inline-start" /> {text('globalModerators')} <Badge variant="secondary">{globalModerators.length}</Badge>
            </Button>
          )}
          {canManageCategories && <Button size="sm" onClick={() => setEditor({ ...emptyCategory })}><Plus data-icon="inline-start" /> {text('addCategory')}</Button>}
        </div>
      </header>

      {error && <Alert variant="destructive"><AlertTriangle /><AlertTitle>{text('loadFailed')}</AlertTitle><AlertDescription>{error}</AlertDescription></Alert>}

      <section className="overflow-hidden border-y bg-background md:rounded-lg md:border">
          {loading ? (
            <div className="flex min-h-32 items-center justify-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-4 animate-spin" />{text('loading')}</div>
          ) : filteredCategories.length === 0 ? (
            <Empty className="min-h-32 rounded-none border-0 py-4">
              <EmptyHeader>
                <EmptyMedia variant="icon"><Search /></EmptyMedia>
                <EmptyTitle>{text('empty')}</EmptyTitle>
                <EmptyDescription>{query ? text('search') : text('manageHint')}</EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <>
              <div className="hidden md:block">
              <Table className="min-w-240 table-fixed">
                <TableHeader className="bg-muted/30"><TableRow>
                  <TableHead className="h-8 w-14">ID</TableHead>
                  <TableHead className="h-8 w-40">{text('name')}</TableHead>
                  {canManageAccess ? <TableHead className="h-8 w-28">{text('visibility')}</TableHead> : null}
                  {canManageCategories ? <TableHead className="h-8 w-28">Slug</TableHead> : null}
                  {canManageCategories ? <TableHead className="h-8">{text('description')}</TableHead> : null}
                  {canManageCategories ? <TableHead className="h-8 w-40">{text('moderators')}</TableHead> : null}
                  {canManageCategories ? <TableHead className="h-8 w-16">{text('sort')}</TableHead> : null}
                  <TableHead className="h-8 w-28 text-right">{text('actions')}</TableHead>
                </TableRow></TableHeader>
                <TableBody>{filteredCategories.map((category) => {
                  const access = overview.categories.find((item) => item.id === category.id)
                  return <TableRow key={category.id}>
                    <TableCell className="py-2 font-mono text-xs text-muted-foreground">{category.id}</TableCell>
                    <TableCell className="py-2"><div className="flex min-w-0 items-center gap-2">{category.icon ? <CategoryIcon icon={category.icon} color={category.color || undefined} /> : <span className="size-2.5 shrink-0 rounded-[3px]" style={{ backgroundColor: category.color || 'var(--muted-foreground)' }} />}<span className="truncate font-medium">{category.category}</span></div></TableCell>
                    {canManageAccess ? <TableCell className="py-2"><Badge variant={access?.isRestricted ? 'secondary' : 'outline'}>{access?.isRestricted ? <LockKeyhole data-icon="inline-start" /> : null}{access?.isRestricted ? text('restricted') : text('unrestricted')}</Badge></TableCell> : null}
                    {canManageCategories ? <TableCell className="truncate py-2 text-muted-foreground">{category.slug || '—'}</TableCell> : null}
                    {canManageCategories ? <TableCell className="truncate py-2 text-muted-foreground">{category.desc || '—'}</TableCell> : null}
                    {canManageCategories ? <TableCell className="py-2"><Button variant="outline" size="sm" onClick={() => setModeratorCategory(category)}><Shield data-icon="inline-start" />{category.moderators?.length ? `${text('moderators')} ${category.moderators.length}` : text('setModerator')}</Button></TableCell> : null}
                    {canManageCategories ? <TableCell className="py-2">{category.sort ?? 0}</TableCell> : null}
                    <TableCell className="py-2"><CategoryActions category={category} canManageCategories={canManageCategories} canManageAccess={canManageAccess} text={text} onEdit={() => setEditor({ ...category })} onDelete={() => setDeleteTarget(category)} onAccess={() => setAccessCategory(category)} /></TableCell>
                  </TableRow>
                })}</TableBody>
              </Table>
              </div>
              <div className="divide-y md:hidden">
                {filteredCategories.map((category) => {
                  const access = overview.categories.find((item) => item.id === category.id)
                  return <article key={category.id} className="flex flex-col gap-2 px-3 py-2.5">
                    <div className="flex items-start justify-between gap-2">
                      <CategoryIdentity category={category} text={text} />
                      {canManageCategories ? <div className="flex shrink-0 gap-0.5"><Button variant="ghost" size="icon-sm" aria-label={text('edit')} onClick={() => setEditor({ ...category })}><Pencil /></Button><Button variant="ghost" size="icon-sm" aria-label={text('remove')} onClick={() => setDeleteTarget(category)}><Trash2 /></Button></div> : null}
                    </div>
                    <div className="flex flex-wrap gap-1.5 pl-5">
                      <Button variant="outline" size="sm" disabled={!canManageCategories} onClick={() => setModeratorCategory(category)}><Users data-icon="inline-start" />{text('moderators')} · {category.moderators?.length || 0}</Button>
                      <Button variant="outline" size="sm" disabled={!canManageAccess} onClick={() => setAccessCategory(category)}><Shield data-icon="inline-start" />{access?.isRestricted ? text('restricted') : text('unrestricted')}</Button>
                    </div>
                  </article>
                })}
              </div>
            </>
          )}
      </section>

      {deleteTarget && <RemovalDialog title={text('confirmDelete')} name={deleteTarget.category} text={text}
        onCancel={() => setDeleteTarget(null)} onConfirm={() => deleteCategory(deleteTarget)} />}
      <CategoryEditor category={editor} api={api} text={text} settingsText={settingsText} onClose={() => setEditor(null)} onSaved={async () => { setEditor(null); await load() }} />
      <ModeratorSheet open={globalOpen} title={text('globalModerators')} description={text('globalHint')} moderators={globalModerators} api={api} text={text} onOpenChange={setGlobalOpen} onChanged={load} />
      <ModeratorSheet open={Boolean(moderatorCategory)} title={moderatorCategory?.category || text('moderators')} description={text('moderators')} moderators={moderatorCategory?.moderators || []} categoryId={moderatorCategory?.id} api={api} text={text} onOpenChange={(open) => !open && setModeratorCategory(null)} onChanged={load} />
      <AccessSheet groupText={groupText} category={accessCategory} overview={overview} api={api} text={text} onClose={() => setAccessCategory(null)} onSaved={load} />
    </AdminPage>
  )
}

function RemovalDialog({ title, name, text, onCancel, onConfirm }: {
  title: string
  name: string
  text: Text
  onCancel(): void
  onConfirm(): Promise<void>
}) {
  const [busy, setBusy] = useState(false)
  async function confirm() {
    setBusy(true)
    try {
      await onConfirm()
    } catch (reason) {
      toast.error(errorMessage(reason, text('saveFailed')))
      setBusy(false)
    }
  }
  return (
    <Dialog open onOpenChange={open => { if (!open && !busy) onCancel() }}>
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className="break-words">{name}</DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="outline" disabled={busy} onClick={onCancel}>{text('cancel')}</Button>
          <Button variant="destructive" disabled={busy} onClick={() => void confirm()}>
            {busy && <Spinner data-icon="inline-start" />}{text('remove')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function CategoryActions({ category, canManageCategories, canManageAccess, text, onEdit, onDelete, onAccess }: {
  category: AdminCategory
  canManageCategories: boolean
  canManageAccess: boolean
  text: Text
  onEdit(): void
  onDelete(): void
  onAccess(): void
}) {
  return <div className="flex items-center justify-end gap-0.5">
    {canManageAccess ? <Button variant="ghost" size="icon-sm" title={text('access')} aria-label={`${text('access')} · ${category.category}`} onClick={onAccess}><LockKeyhole /></Button> : null}
    {canManageCategories && <>
      <Button variant="ghost" size="icon-sm" title={text('edit')} aria-label={`${text('edit')} · ${category.category}`} onClick={onEdit}><Pencil /></Button>
      <Button variant="ghost" size="icon-sm" className="text-destructive hover:text-destructive" title={text('remove')} aria-label={`${text('remove')} · ${category.category}`} onClick={onDelete}><Trash2 /></Button>
    </>}
  </div>
}

function CategoryIdentity({ category, text }: { category: AdminCategory; text: Text }) {
  return <div className="flex min-w-0 items-start gap-2">
    <span className="mt-1 size-2.5 shrink-0 rounded-full ring-1 ring-border" style={{ backgroundColor: category.color || 'var(--muted-foreground)' }} />
    <div className="min-w-0">
      <div className="flex min-w-0 items-center gap-1 font-medium">
        <CategoryIcon icon={category.icon} color={category.color || undefined} />
        <span className="truncate">{category.category}</span>
      </div>
      {category.desc ? <div className="line-clamp-1 text-xs text-muted-foreground">{category.desc}</div> : null}
      <div className="mt-1 flex flex-wrap gap-1">
        <Badge variant="outline" className="font-mono font-normal">{category.slug || '—'}</Badge>
        <Badge variant="secondary">{text('sort')} {category.sort ?? 0}</Badge>
      </div>
    </div>
  </div>
}

function CategoryEditor({ category, api, text, settingsText, onClose, onSaved }: { category: AdminCategory | null; api: GooseAdminApi; text: Text; settingsText: SettingsText; onClose(): void; onSaved(): Promise<void> }) {
  const [form, setForm] = useState(emptyCategory)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => { if (category) { setForm({ ...emptyCategory, ...category }); setError('') } }, [category])
  const iconName = categoryIconName(form.icon)

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    if (!form.category.trim()) { setError(text('categoryRequired')); return }
    setSaving(true); setError('')
    try {
      await api.categories.save({ ...form, category: form.category.trim(), slug: form.slug?.trim() })
      toast.success(text('categorySaved'))
      await onSaved()
    } catch (reason) { setError(errorMessage(reason, text('saveFailed'))) } finally { setSaving(false) }
  }

  return (
    <Dialog open={Boolean(category)} onOpenChange={open => !open && onClose()}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-xl">
        <DialogHeader className="shrink-0 px-5 pt-5 pb-3">
          <DialogTitle>{category?.id ? text('edit') : text('addCategory')}</DialogTitle>
          <DialogDescription className="sr-only">{text('categoryFormHint')}</DialogDescription>
        </DialogHeader>
        <form id="category-form" onSubmit={submit} className="min-h-0 space-y-5 overflow-y-auto overscroll-contain px-5 pt-1 pb-5">
          <div className="grid gap-3 sm:grid-cols-2">
            <Field data-invalid={Boolean(error)}>
              <FieldLabel htmlFor="category-name">{text('name')}</FieldLabel>
              <Input id="category-name" autoFocus value={form.category} onChange={event => setForm({ ...form, category: event.target.value })} />
              <FieldError>{error}</FieldError>
            </Field>
            <Field>
              <FieldLabel htmlFor="category-slug">{text('slug')}</FieldLabel>
              <Input id="category-slug" value={form.slug || ''} onChange={event => setForm({ ...form, slug: event.target.value })} />
            </Field>
            <Field className="sm:col-span-2">
              <FieldLabel htmlFor="category-description">{text('description')}</FieldLabel>
              <Input id="category-description" value={form.desc || ''} onChange={event => setForm({ ...form, desc: event.target.value })} />
            </Field>
          </div>
          <div className="space-y-2">
            <div className="grid grid-cols-2 items-start gap-3 sm:grid-cols-[1fr_1fr_5rem]">
              <NavigationIconField
                label={text('icon')}
                value={iconName}
                displayValue={iconName ?? form.icon}
                preview={<CategoryIcon icon={form.icon} color={form.color || undefined} />}
                onSelect={name => setForm(current => ({ ...current, icon: encodeCategoryIcon(name) }))}
                text={settingsText}
              />
              <Field>
                <FieldLabel htmlFor="category-color">{text('color')}</FieldLabel>
                <ColorPicker id="category-color" label={text('color')} className="w-full" value={form.color || '#3b82f6'} onChange={color => setForm({ ...form, color })} />
              </Field>
              <Field>
                <FieldLabel htmlFor="category-sort">{text('sort')}</FieldLabel>
                <Input id="category-sort" aria-describedby="category-sort-hint" type="number" value={form.sort ?? 0} onChange={event => setForm({ ...form, sort: Number(event.target.value) || 0 })} />
              </Field>
            </div>
            <FieldDescription id="category-sort-hint">{text('categorySortHint')}</FieldDescription>
          </div>
          <div className="grid items-start gap-3 border-t pt-4 sm:grid-cols-2">
            <Field>
              <FieldLabel htmlFor="category-type">{text('categoryType')}</FieldLabel>
              <Select value={String(form.categoryType ?? 0)} onValueChange={value => setForm({ ...form, categoryType: value === '1' ? 1 : 0 })}>
                <SelectTrigger id="category-type"><SelectValue /></SelectTrigger>
                <SelectContent>
                  <SelectItem value="0">{text('discussionCategory')}</SelectItem>
                  <SelectItem value="1">{text('questionCategory')}</SelectItem>
                </SelectContent>
              </Select>
            </Field>
            {form.categoryType === 1 && (
              <Field>
                <FieldLabel htmlFor="category-auto-close">{settingsText('autoCloseDaysLabel')}</FieldLabel>
                <Input id="category-auto-close" type="number" min={0} max={36500} step={1} required
                  aria-describedby="category-auto-close-hint" className="w-24"
                  value={form.autoCloseDays ?? 0} onChange={event => setForm({ ...form, autoCloseDays: Number(event.target.value) })} />
                <FieldDescription id="category-auto-close-hint">{settingsText('autoCloseDays')}</FieldDescription>
              </Field>
            )}
          </div>
        </form>
        <DialogFooter className="shrink-0 flex-row justify-end border-t px-5 py-3">
          <Button type="button" variant="outline" onClick={onClose}>{text('cancel')}</Button>
          <Button form="category-form" type="submit" disabled={saving}>
            {saving ? <Spinner data-icon="inline-start" /> : null}
            {saving ? text('saving') : text('save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function ModeratorSheet({ open, title, description, moderators, categoryId, api, text, onOpenChange, onChanged }: { open: boolean; title: string; description: string; moderators: AdminCategoryModerator[]; categoryId?: number; api: GooseAdminApi; text: Text; onOpenChange(open: boolean): void; onChanged(): Promise<void> }) {
  const [query, setQuery] = useState('')
  const [users, setUsers] = useState<UserSearchHit[]>([])
  const [removeTarget, setRemoveTarget] = useState<AdminCategoryModerator | null>(null)
  const [searching, setSearching] = useState(false)
  const [searchError, setSearchError] = useState('')
  const beginSearchRequest = useLatestRequest();
  useEffect(() => {
    const isCurrent = beginSearchRequest();
    const value = query.trim()
    setUsers([])
    setSearchError('')
    setSearching(open && Boolean(value))
    if (!open || !value) return
    const timer = window.setTimeout(() => void searchUsers(), 220)
    async function searchUsers() {
      try {
        const hits = await api.users.lookup({ query: value, byId: /^\d+$/.test(value), limit: 8 })
        if (isCurrent()) setUsers(hits)
      } catch (reason) {
        if (isCurrent()) setSearchError(errorMessage(reason, text('loadFailed')))
      } finally {
        if (isCurrent()) setSearching(false)
      }
    }
    return () => { window.clearTimeout(timer) }
  }, [api, open, query, beginSearchRequest, text])

  async function add(user: UserSearchHit) {
    try {
      if (categoryId) await api.categories.addModerator(categoryId, { userId: user.id })
      else await api.moderators.add({ userId: user.id })
      toast.success(text('moderatorAdded')); setQuery(''); setUsers([]); await onChanged()
    } catch (reason) { toast.error(errorMessage(reason, text('saveFailed'))) }
  }
  async function remove(item: AdminCategoryModerator) {
    if (categoryId) await api.categories.deleteModerator(item.id)
    else await api.moderators.delete(item.id)
    setRemoveTarget(null)
    toast.success(text('moderatorRemoved'))
    await onChanged()
  }

  return <Sheet open={open} onOpenChange={onOpenChange}><SheetContent className="w-full overflow-y-auto sm:max-w-md"><SheetHeader><SheetTitle>{title}</SheetTitle><SheetDescription>{description}</SheetDescription></SheetHeader><div className="flex flex-col gap-5 px-4">
    <Field><FieldLabel htmlFor={`moderator-search-${categoryId || 'global'}`}>{text('addModerator')}</FieldLabel><div className="relative"><Search className="absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" /><Input id={`moderator-search-${categoryId || 'global'}`} value={query} onChange={(event) => setQuery(event.target.value)} placeholder={text('searchUser')} className="pl-8" />{searching && <LoaderCircle className="absolute right-2.5 top-1/2 size-4 -translate-y-1/2 animate-spin text-muted-foreground" />}</div></Field>
    {searchError && <p role="alert" className="text-sm text-destructive">{searchError}</p>}
    {Boolean(query.trim()) && !searching && !searchError && <div className="rounded-lg border p-1">{users.length ? users.map((user) => <button type="button" key={user.id} onClick={() => void add(user)} className="flex w-full items-center gap-3 rounded-md p-2 text-left hover:bg-muted"><UserAvatar user={{ ...user, userId: Number(user.id) }} /><span className="min-w-0 flex-1"><span className="block truncate text-sm font-medium">{user.username}</span><span className="block truncate text-xs text-muted-foreground">{user.nickname || `#${user.id}`}</span></span><UserPlus className="size-4" /></button>) : <p className="p-3 text-center text-sm text-muted-foreground">{text('noUsers')}</p>}</div>}
    <div className="flex flex-col gap-2">{moderators.map((item) => <div key={item.id} className="flex items-center gap-3 rounded-lg border p-2"><UserAvatar user={item} /><span className="min-w-0 flex-1 truncate text-sm font-medium">{item.username}</span><Badge variant={item.status === 1 ? 'secondary' : 'outline'}>{item.status === 1 ? text('active') : text('disabled')}</Badge><Button variant="ghost" size="icon-sm" aria-label={text('remove')} onClick={() => setRemoveTarget(item)}><Trash2 /></Button></div>)}</div>
  </div>
    {removeTarget && <RemovalDialog title={text('confirmRemove')} name={removeTarget.username} text={text}
      onCancel={() => setRemoveTarget(null)} onConfirm={() => remove(removeTarget)} />}
    </SheetContent></Sheet>
}

function AccessSheet({ category, overview, api, text, groupText, onClose, onSaved }: { category: AdminCategory | null; overview: AccessControlOverview; api: GooseAdminApi; text: Text; groupText: GroupText; onClose(): void; onSaved(): Promise<void> }) {
  const [levels, setLevels] = useState<Record<number, number>>({})
  const [saving, setSaving] = useState(false)
  const accessMeta = overview.categories.find((item) => item.id === category?.id)
  useEffect(() => {
    if (!category) return
    setLevels(Object.fromEntries(overview.groups.map((group) => [group.id, group.grants.find((grant) => grant.categoryId === category.id)?.level || 0])))
  }, [category, overview])
  const groups = [...overview.groups].sort((left, right) => groupPriority(left.systemKey) - groupPriority(right.systemKey) || left.name.localeCompare(right.name))
  const everyone = groups.find((group) => group.systemKey === 'everyone')
  const restricted = everyone ? (levels[everyone.id] || 0) < 1 : true
  const currentEveryoneLevel = everyone?.grants.find((grant) => grant.categoryId === category?.id)?.level || 0
  const becomingRestricted = Boolean(everyone && currentEveryoneLevel >= 1 && restricted)
  const noAudience = groups.filter((group) => group.status === 1).every((group) => (levels[group.id] || 0) < 1)
  const conflict = Boolean(becomingRestricted && accessMeta && accessMeta.multiCategoryTopicCount > 0)
  const dirty = groups.some((group) => group.status === 1 && (levels[group.id] || 0) !== (group.grants.find((grant) => grant.categoryId === category?.id)?.level || 0))
  async function save() {
    if (!category || conflict) return
    setSaving(true)
    try {
      await api.categories.saveAccess(category.id, groups.filter((group) => group.status === 1).map((group) => ({ accessGroupId: group.id, level: levels[group.id] || 0 })))
      toast.success(text('accessSaved')); onClose(); await onSaved()
    } catch (reason) { toast.error(errorMessage(reason, text('saveFailed'))) } finally { setSaving(false) }
  }
  return <Sheet open={Boolean(category)} onOpenChange={(open) => !open && onClose()}><SheetContent className="w-full overflow-y-auto sm:max-w-lg"><SheetHeader><SheetTitle>{category?.category} · {text('access')}</SheetTitle><SheetDescription>{text('accessHint')}</SheetDescription></SheetHeader><div className="flex flex-col gap-3 px-4">
    {conflict && <Alert variant="destructive"><AlertTriangle /><AlertTitle>{text('restricted')}</AlertTitle><AlertDescription>{text('accessConflict')}</AlertDescription></Alert>}
    {becomingRestricted && !conflict && <Alert><AlertTriangle /><AlertTitle>{text('restricted')}</AlertTitle><AlertDescription>{text('legacyImages')}</AlertDescription></Alert>}
    {noAudience && <Alert variant="destructive"><AlertTriangle /><AlertDescription>{text('noAudience')}</AlertDescription></Alert>}
    {groups.map((group) => <div key={group.id} className={`flex items-center justify-between gap-4 rounded-lg border p-3 ${group.status !== 1 ? 'opacity-55' : ''}`}><div className="min-w-0"><div className="truncate text-sm font-medium">{accessGroupName(group, groupText) || group.systemKey}</div><div className="mt-0.5 text-xs text-muted-foreground">{group.systemKey || group.joinMode}</div></div><Select disabled={group.status !== 1} value={String(levels[group.id] || 0)} onValueChange={(value) => setLevels({ ...levels, [group.id]: Number(value) })}><SelectTrigger className="w-36"><SelectValue /></SelectTrigger><SelectContent>{[[0, 'none'], [1, 'read'], [2, 'reply'], [3, 'create'], [4, 'manage']].map(([level, key]) => <SelectItem key={level} value={String(level)}>{text(key as AdminTextKey)}</SelectItem>)}</SelectContent></Select></div>)}
  </div><SheetFooter className="flex-row justify-end"><Button variant="outline" onClick={onClose}>{text('cancel')}</Button><Button disabled={saving || conflict || !everyone || !dirty} onClick={() => void save()}>{saving ? <Spinner data-icon="inline-start" /> : null}{saving ? text('saving') : text('save')}</Button></SheetFooter></SheetContent></Sheet>
}

function UserAvatar({ user }: { user: { userId: number; username: string; nickname?: string; avatarUrl?: string | null } }) {
  return <Avatar className="size-8"><AvatarImage src={user.avatarUrl || undefined} alt={user.username} /><AvatarFallback userId={user.userId}>{avatarInitial(user.nickname, user.username)}</AvatarFallback></Avatar>
}

function groupPriority(systemKey?: string) {
  if (systemKey === 'everyone') return 0
  if (systemKey === 'registered') return 1
  return 2
}
