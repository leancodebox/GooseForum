import { useAdminPageReady } from '../page-ready'
import { avatarInitial } from "@gooseforum/ui/lib/avatar-initial";
import { errorMessage } from '../error-message'
import { AdminPage } from '../components/admin-page'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { useLatestRequest } from '@gooseforum/runtime'
import type { AccessControlOverview, AccessGroup, AccessGroupMember, GooseAdminApi } from '@gooseforum/client'
import { Alert, AlertDescription, AlertTitle } from '@gooseforum/ui/components/alert'
import { Avatar, AvatarFallback, AvatarImage } from '@gooseforum/ui/components/avatar'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@gooseforum/ui/components/dropdown-menu'
import { Empty, EmptyHeader, EmptyMedia, EmptyTitle } from '@gooseforum/ui/components/empty'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@gooseforum/ui/components/field'
import { Input } from '@gooseforum/ui/components/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Switch } from '@gooseforum/ui/components/switch'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@gooseforum/ui/components/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@gooseforum/ui/components/tabs'
import { AlertTriangle, Check, ChevronDown, Ellipsis, Clock3, LockKeyhole, Pencil, Plus, RefreshCw, Search, ShieldCheck, Trash2, UserPlus, UsersRound } from 'lucide-react'
import { toast } from '@gooseforum/ui/components/sonner'
import { accessGroupName, type AccessGroupTextKey } from '../access-groups-i18n'
import { shouldUseClientNavigation } from '../navigation'

type Text = (key: AccessGroupTextKey) => string
type GroupForm = { id: number; name: string; joinMode: 'invite_only' | 'application'; status: number }

const emptyOverview: AccessControlOverview = { groups: [], categories: [] }
const emptyGroupForm: GroupForm = { id: 0, name: '', joinMode: 'invite_only', status: 1 }

export function AccessGroupsManagementPage({ api, text, onNavigate }: { api: GooseAdminApi; text: Text; onNavigate(path: string): void }) {
  const [overview, setOverview] = useState<AccessControlOverview>(emptyOverview)
  const [selectedGroupId, setSelectedGroupId] = useState(0)
  const [pickerOpen, setPickerOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  useAdminPageReady(loading, error)
  const [groupForm, setGroupForm] = useState<GroupForm | null>(null)
  const [deletingGroup, setDeletingGroup] = useState<AccessGroup | null>(null)
  const [deletingMember, setDeletingMember] = useState<AccessGroupMember | null>(null)

  const beginRequest = useLatestRequest();
  const load = useCallback(async (preferredGroupId?: number) => {
    const isCurrent = beginRequest();
    setLoading(true)
    setError(null)
    try {
      const result = await api.accessGroups.overview()
      if (!isCurrent()) return;
      setOverview(result)
      setSelectedGroupId(currentId => {
        const id = preferredGroupId ?? currentId
        return result.groups.some(group => group.id === id) ? id : result.groups[0]?.id ?? 0
      })
    } catch (reason) {
      if (!isCurrent()) return;
      setError(errorMessage(reason, ''))
    } finally {
      if (isCurrent()) setLoading(false)
    }
  }, [beginRequest, api])

  useEffect(() => { void load() }, [load])

  const selectedGroup = overview.groups.find((group) => group.id === selectedGroupId)
  const filteredGroups = useMemo(() => {
    const needle = query.trim().toLocaleLowerCase()
    if (!needle) return overview.groups
    return overview.groups.filter((group) => `${accessGroupName(group, text)} ${group.name} ${group.systemKey || group.joinMode}`.toLocaleLowerCase().includes(needle))
  }, [overview.groups, query, text])
  const selectedMembers = useMemo(() => [...(selectedGroup?.members || [])].sort((left, right) => {
    if (left.status !== right.status) return right.status - left.status
    if (left.memberRole !== right.memberRole) return left.memberRole === 'manager' ? -1 : 1
    return left.userId - right.userId
  }), [selectedGroup])

  function selectGroup(group: AccessGroup) {
    setSelectedGroupId(group.id)
    setPickerOpen(false)
  }

  return <AdminPage>
    <header className="flex items-center justify-between gap-3">
      <div className="min-w-0"><h2 className="text-lg font-semibold tracking-tight">{text('title')}</h2><p className="truncate text-xs text-muted-foreground">{text('description')}</p></div>
      <Button size="sm" onClick={() => setGroupForm({ ...emptyGroupForm })}><Plus data-icon="inline-start" />{text('create')}</Button>
    </header>

    {error !== null ? <Alert variant="destructive"><AlertTriangle /><AlertTitle>{text('loadFailed')}</AlertTitle><AlertDescription className="flex items-center justify-between gap-3"><span>{error || text('loadFailed')}</span><Button variant="outline" size="sm" onClick={() => void load()}>{text('retry')}</Button></AlertDescription></Alert> : null}

    <div className="grid items-start gap-4 md:flex-1 md:items-stretch md:grid-cols-[13rem_minmax(0,1fr)] xl:grid-cols-[15rem_minmax(0,1fr)]">
      <aside className="min-w-0 md:border-r md:pr-3">
        <Button variant="outline" className="w-full justify-between md:hidden" aria-expanded={pickerOpen} aria-controls="access-group-picker" onClick={() => setPickerOpen(!pickerOpen)}>
          <span className="min-w-0 truncate">{selectedGroup ? accessGroupName(selectedGroup, text) : text('groups')}</span><ChevronDown />
        </Button>
        <div id="access-group-picker" className={pickerOpen ? 'space-y-2 pt-2 md:pt-0' : 'hidden space-y-2 md:block'}>
          <div className="flex items-center gap-1">
            <label className="relative min-w-0 flex-1"><Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" /><Input aria-label={text('groups')} value={query} onChange={event => setQuery(event.target.value)} className="h-8 pl-8 text-sm" placeholder={text('searchGroups')} /></label>
            <Button variant="ghost" size="icon-sm" disabled={loading} aria-label={text('refresh')} onClick={() => void load()}><RefreshCw className={loading ? 'animate-spin' : undefined} /></Button>
          </div>
          {loading && !overview.groups.length ? <GroupListEmpty icon={<Spinner />} title={text('loading')} /> : !filteredGroups.length ? <GroupListEmpty icon={<Search />} title={overview.groups.length ? text('noMatchingGroups') : text('noGroups')} /> :
            <nav aria-label={text('groups')} className="space-y-3">
              {[true, false].map(system => {
                const groups = filteredGroups.filter(group => Boolean(group.systemKey) === system)
                return groups.length > 0 && <section key={String(system)}>
                  <h3 className="px-2 py-1 text-xs font-medium text-muted-foreground">{text(system ? 'systemGroup' : 'customGroups')}</h3>
                  {groups.map(group => {
                    const pending = group.members.filter(member => member.status === 2).length
                    return <Button key={group.id} variant="ghost" aria-current={selectedGroupId === group.id ? 'true' : undefined} onClick={() => selectGroup(group)} className="h-auto min-h-8 w-full justify-start px-2 py-1.5 text-left aria-[current=true]:bg-primary/10 aria-[current=true]:text-primary">
                      <span className="min-w-0 flex-1 truncate">{accessGroupName(group, text)}</span>
                      {group.status !== 1 && <span className="text-xs text-muted-foreground">{text('disabled')}</span>}
                      {!system && <span className="text-xs text-muted-foreground">{activeMemberCount(group)} {text('memberCount')}</span>}
                      {!system && pending > 0 && <Badge variant="secondary">{pending} {text('pendingCount')}</Badge>}
                    </Button>
                  })}
                </section>
              })}
            </nav>}
        </div>
      </aside>

      <div className="min-h-72 min-w-0 md:min-h-96">
        {selectedGroup ? <GroupDetails key={selectedGroup.id} group={selectedGroup} members={selectedMembers} overview={overview} api={api} text={text} loading={loading} onEdit={() => setGroupForm({ id: selectedGroup.id, name: selectedGroup.name, joinMode: selectedGroup.joinMode === 'application' ? 'application' : 'invite_only', status: selectedGroup.status })} onDelete={() => setDeletingGroup(selectedGroup)} onDeleteMember={setDeletingMember} onReload={load} onNavigate={onNavigate} /> : <section className="flex min-h-[inherit]"><Empty className="border-0"><EmptyHeader><EmptyMedia variant="icon"><UsersRound /></EmptyMedia><EmptyTitle>{loading ? text('loading') : text('selectGroup')}</EmptyTitle></EmptyHeader></Empty></section>}
      </div>
    </div>

    <GroupEditor value={groupForm} api={api} text={text} onClose={() => setGroupForm(null)} onSaved={async (id) => { setGroupForm(null); await load(id) }} />
    <ConfirmDialog open={Boolean(deletingGroup)} title={deletingGroup ? text('deleteGroupTitle') + ' · ' + deletingGroup.name : text('deleteGroupTitle')} description={text('deleteGroupConfirm')} confirmText={text('delete')} apiCall={async () => { if (deletingGroup) await api.accessGroups.delete(deletingGroup.id) }} onClose={() => setDeletingGroup(null)} onDone={async () => { toast.success(text('groupDeleted')); setDeletingGroup(null); await load() }} text={text} />
    <ConfirmDialog open={Boolean(deletingMember)} title={text('removeMemberTitle')} description={text('removeMemberConfirm')} confirmText={text('removeMember')} apiCall={async () => { if (deletingMember && selectedGroup) await api.accessGroups.deleteMember(selectedGroup.id, deletingMember.id) }} onClose={() => setDeletingMember(null)} onDone={async () => { toast.success(text('memberDeleted')); setDeletingMember(null); await load() }} text={text} />
  </AdminPage>
}

function GroupDetails({ group, members, overview, api, text, loading, onEdit, onDelete, onDeleteMember, onReload, onNavigate }: { group: AccessGroup; members: AccessGroupMember[]; overview: AccessControlOverview; api: GooseAdminApi; text: Text; loading: boolean; onEdit(): void; onDelete(): void; onDeleteMember(member: AccessGroupMember): void; onReload(): Promise<void>; onNavigate(path: string): void }) {
  const pendingCount = group.members.filter((member) => member.status === 2).length
  const permissions = <PermissionsPanel group={group} overview={overview} text={text} onNavigate={onNavigate} />
  return <section className="min-w-0">
    <div className="flex flex-col gap-2 border-b pb-3 sm:flex-row sm:items-start sm:justify-between">
      <div className="min-w-0"><div className="flex flex-wrap items-center gap-2"><h2 className="truncate text-lg font-semibold">{accessGroupName(group, text)}</h2>{group.systemKey ? <Badge variant="secondary"><ShieldCheck data-icon="inline-start" />{text('systemGroup')}</Badge> : null}<Badge variant={group.status === 1 ? 'outline' : 'destructive'}>{group.status === 1 ? text('enabled') : text('disabled')}</Badge></div>
        <p className="mt-1 text-sm text-muted-foreground">{group.systemKey ? text('systemImmutable') : group.joinMode === 'application' ? text('joinApplicationDescription') : text('joinInviteDescription')}</p>
        <div className="mt-1.5 flex flex-wrap gap-3 text-xs text-muted-foreground">{!group.systemKey && <span>{activeMemberCount(group)} {text('memberCount')}</span>}{pendingCount ? <span>{pendingCount} {text('pendingCount')}</span> : null}<span>{group.grants.filter((grant) => grant.level > 0).length} {text('grantCount')}</span></div>
      </div>
      {!group.systemKey ? <div className="flex shrink-0 gap-1"><Button variant="outline" size="sm" onClick={onEdit}><Pencil data-icon="inline-start" />{text('edit')}</Button><DropdownMenu><DropdownMenuTrigger asChild><Button variant="ghost" size="icon-sm" aria-label={text('actions')}><Ellipsis /></Button></DropdownMenuTrigger><DropdownMenuContent align="end"><DropdownMenuItem variant="destructive" onSelect={onDelete}><Trash2 />{text('delete')}</DropdownMenuItem></DropdownMenuContent></DropdownMenu></div> : null}
    </div>

    {group.systemKey ? <div className="mt-3">{permissions}</div> :
      <Tabs defaultValue="members" className="mt-3 min-w-0 gap-3">
        <TabsList>
          <TabsTrigger value="members"><UsersRound />{text('members')}{pendingCount > 0 && <Badge variant="secondary">{pendingCount}</Badge>}</TabsTrigger>
          <TabsTrigger value="permissions"><LockKeyhole />{text('categoryPermissions')}</TabsTrigger>
        </TabsList>
        <TabsContent value="members"><MembersPanel group={group} members={members} api={api} text={text} loading={loading} onDelete={onDeleteMember} onReload={onReload} /></TabsContent>
        <TabsContent value="permissions">{permissions}</TabsContent>
      </Tabs>}
  </section>
}

function PermissionsPanel({ group, overview, text, onNavigate }: { group: AccessGroup; overview: AccessControlOverview; text: Text; onNavigate(path: string): void }) {
  const [filter, setFilter] = useState('granted')
  const categories = filter === 'all' ? overview.categories : overview.categories.filter(category => grantLevel(group, category.id) > 0)
  return <div className="flex flex-col gap-2"><div className="flex flex-wrap items-center justify-between gap-2">
    <Select value={filter} onValueChange={setFilter}><SelectTrigger aria-label={text('categoryPermissions')}><SelectValue /></SelectTrigger><SelectContent>
      <SelectItem value="granted">{text('grantedCategories')}</SelectItem><SelectItem value="all">{text('allCategories')}</SelectItem>
    </SelectContent></Select>
    <Button variant="outline" size="sm" asChild><a href="/admin/categories" onClick={(event) => { if (!shouldUseClientNavigation(event)) return; event.preventDefault(); onNavigate('/admin/categories') }}><Pencil data-icon="inline-start" />{text('manageCategoryPermissions')}</a></Button></div>
    <Table containerProps={{ className: "min-w-0 rounded-lg border" }}><TableHeader className="bg-muted/30"><TableRow><TableHead className="h-8">{text('category')}</TableHead><TableHead className="h-8">{text('categoryVisibility')}</TableHead><TableHead className="h-8 w-40">{text('groupGrant')}</TableHead></TableRow></TableHeader><TableBody>{categories.length ? categories.map((category) => <TableRow key={category.id}><TableCell className="py-2"><span className="flex items-center gap-2 font-medium"><span className="size-2.5 rounded-[3px]" style={{ backgroundColor: category.color || '#64748b' }} />{category.name}</span></TableCell><TableCell className="py-2"><Badge variant={category.isRestricted ? 'secondary' : 'outline'}>{category.isRestricted ? <LockKeyhole data-icon="inline-start" /> : <Check data-icon="inline-start" />}{category.isRestricted ? text('restricted') : text('public')}</Badge></TableCell><TableCell className="py-2"><Badge variant="outline">{levelLabel(grantLevel(group, category.id), text)}</Badge></TableCell></TableRow>) : <TableRow><TableCell colSpan={3} className="h-24 text-center text-muted-foreground">{text(overview.categories.length ? 'noGrantedCategories' : 'noCategories')}</TableCell></TableRow>}</TableBody></Table>
  </div>
}

function MembersPanel({ group, members, api, text, loading, onDelete, onReload }: { group: AccessGroup; members: AccessGroupMember[]; api: GooseAdminApi; text: Text; loading: boolean; onDelete(member: AccessGroupMember): void; onReload(): Promise<void> }) {
  const [adding, setAdding] = useState(false)
  const [username, setUsername] = useState('')
  const [role, setRole] = useState<'member' | 'manager'>('member')
  const [saving, setSaving] = useState(false)
  const [reviewing, setReviewing] = useState(0)
  async function addMember(event: React.FormEvent) {
    event.preventDefault()
    const value = username.trim()
    if (!value || saving) return
    setSaving(true)
    try { await api.accessGroups.saveMember({ groupId: group.id, memberRole: role, ...(/^\d+$/.test(value) ? { userId: Number(value) } : { username: value }) }); setUsername(''); setAdding(false); toast.success(text('memberSaved')); await onReload() } catch (reason) { toast.error(errorMessage(reason, text('saveFailed'))) } finally { setSaving(false) }
  }
  async function review(memberId: number, approve: boolean) {
    if (reviewing) return
    setReviewing(memberId)
    try { await api.accessGroups.reviewApplication(group.id, memberId, approve); toast.success(text(approve ? 'applicationApproved' : 'applicationRejected')); await onReload() } catch (reason) { toast.error(errorMessage(reason, text('saveFailed'))) } finally { setReviewing(0) }
  }
  return <div className="flex flex-col gap-2"><div className="flex justify-end"><Button size="sm" variant="outline" aria-expanded={adding} disabled={saving || group.status !== 1} onClick={() => setAdding(!adding)}><UserPlus />{text(adding ? 'cancel' : 'addMember')}</Button></div>{adding && <form onSubmit={addMember} className="grid gap-2 rounded-lg border bg-muted/20 p-2 lg:grid-cols-[minmax(0,1fr)_9rem_auto] lg:items-end"><Field><FieldLabel htmlFor="access-member">{text('username')}</FieldLabel><Input id="access-member" value={username} onChange={(event) => setUsername(event.target.value)} disabled={saving || group.status !== 1} placeholder={text('usernamePlaceholder')} /></Field><Field><FieldLabel>{text('role')}</FieldLabel><Select value={role} disabled={saving || group.status !== 1} onValueChange={(value) => setRole(value as 'member' | 'manager')}><SelectTrigger className="w-full"><SelectValue /></SelectTrigger><SelectContent><SelectGroup><SelectItem value="member">{text('roleMember')}</SelectItem><SelectItem value="manager">{text('roleManager')}</SelectItem></SelectGroup></SelectContent></Select></Field><Button type="submit" disabled={saving || loading || group.status !== 1 || !username.trim()}>{saving ? <Spinner data-icon="inline-start" /> : <UserPlus data-icon="inline-start" />}{text('addMember')}</Button></form>}
    <Table containerProps={{ className: "min-w-0 rounded-lg border" }}><TableHeader className="bg-muted/30"><TableRow><TableHead className="h-8">{text('member')}</TableHead><TableHead className="h-8">{text('role')}</TableHead><TableHead className="h-8">{text('status')}</TableHead><TableHead className="h-8 w-40 text-right">{text('actions')}</TableHead></TableRow></TableHeader><TableBody>{members.length ? members.map((member) => <TableRow key={member.id}><TableCell className="py-2"><div className="flex items-center gap-2"><Avatar className="size-8"><AvatarImage src={member.avatarUrl || undefined} alt={member.username} /><AvatarFallback userId={member.userId}>{avatarInitial(member.nickname, member.username)}</AvatarFallback></Avatar><span className="min-w-0"><span className="block truncate font-medium">{member.username || `#${member.userId}`}</span><span className="block font-mono text-xs text-muted-foreground">ID {member.userId}</span></span></div></TableCell><TableCell className="py-2"><Badge variant="outline">{member.memberRole === 'manager' ? text('roleManager') : text('roleMember')}</Badge></TableCell><TableCell className="py-2"><Badge variant={member.status === 2 ? 'secondary' : 'outline'}>{member.status === 2 ? <Clock3 data-icon="inline-start" /> : <Check data-icon="inline-start" />}{member.status === 2 ? text('pending') : text('active')}</Badge></TableCell><TableCell className="py-2"><div className="flex justify-end gap-1">{member.status === 2 ? <><Button variant="outline" size="sm" disabled={Boolean(reviewing)} onClick={() => void review(member.id, false)}>{text('reject')}</Button><Button size="sm" disabled={Boolean(reviewing)} onClick={() => void review(member.id, true)}>{text('approve')}</Button></> : <Button variant="ghost" size="icon-sm" title={text('removeMember')} onClick={() => onDelete(member)}><Trash2 /></Button>}</div></TableCell></TableRow>) : <TableRow><TableCell colSpan={4} className="h-24 text-center text-muted-foreground">{text('noMembers')}</TableCell></TableRow>}</TableBody></Table>
  </div>
}

function GroupEditor({ value, api, text, onClose, onSaved }: { value: GroupForm | null; api: GooseAdminApi; text: Text; onClose(): void; onSaved(id: number): Promise<void> }) {
  const [form, setForm] = useState(emptyGroupForm)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => { if (value) { setForm(value); setError('') } }, [value])
  async function submit(event: React.FormEvent) {
    event.preventDefault()
    if (!form.name.trim()) { setError(text('groupNameRequired')); return }
    setSaving(true)
    try { const id = await api.accessGroups.save({ ...form, name: form.name.trim() }); toast.success(text('groupSaved')); await onSaved(id) } catch (reason) { setError(errorMessage(reason, text('saveFailed'))) } finally { setSaving(false) }
  }
  return <Dialog open={Boolean(value)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent><DialogHeader><DialogTitle>{form.id ? text('editGroup') : text('createGroup')}</DialogTitle><DialogDescription>{text('groupFormHint')}</DialogDescription></DialogHeader><form id="access-group-form" onSubmit={submit}><FieldGroup><Field data-invalid={Boolean(error)}><FieldLabel htmlFor="access-group-name">{text('groupName')}</FieldLabel><Input id="access-group-name" autoFocus aria-invalid={Boolean(error)} value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} placeholder={text('groupNamePlaceholder')} /><FieldError>{error}</FieldError></Field><Field><FieldLabel>{text('joinMode')}</FieldLabel><Select value={form.joinMode} onValueChange={(value) => setForm({ ...form, joinMode: value as GroupForm['joinMode'] })}><SelectTrigger className="w-full"><SelectValue /></SelectTrigger><SelectContent><SelectGroup><SelectItem value="invite_only">{text('inviteOnly')}</SelectItem><SelectItem value="application">{text('application')}</SelectItem></SelectGroup></SelectContent></Select></Field><Field orientation="horizontal"><div className="flex-1"><FieldLabel>{text('enabled')}</FieldLabel><FieldDescription>{text('enabledHint')}</FieldDescription></div><Switch checked={form.status === 1} onCheckedChange={(checked) => setForm({ ...form, status: checked ? 1 : 0 })} /></Field></FieldGroup></form><DialogFooter><Button variant="outline" disabled={saving} onClick={onClose}>{text('cancel')}</Button><Button form="access-group-form" type="submit" disabled={saving}>{saving ? <Spinner data-icon="inline-start" /> : null}{saving ? text('saving') : text('save')}</Button></DialogFooter></DialogContent></Dialog>
}

function ConfirmDialog({ open, title, description, confirmText, apiCall, onClose, onDone, text }: { open: boolean; title: string; description: string; confirmText: string; apiCall(): Promise<void>; onClose(): void; onDone(): Promise<void>; text: Text }) {
  const [saving, setSaving] = useState(false)
  async function confirm() { setSaving(true); try { await apiCall(); await onDone() } catch (reason) { toast.error(errorMessage(reason, text('deleteFailed'))) } finally { setSaving(false) } }
  return <Dialog open={open} onOpenChange={(next) => !next && !saving && onClose()}><DialogContent><DialogHeader><DialogTitle>{title}</DialogTitle><DialogDescription>{description}</DialogDescription></DialogHeader><DialogFooter><Button variant="outline" disabled={saving} onClick={onClose}>{text('cancel')}</Button><Button variant="destructive" disabled={saving} onClick={() => void confirm()}>{saving ? <Spinner data-icon="inline-start" /> : <Trash2 data-icon="inline-start" />}{confirmText}</Button></DialogFooter></DialogContent></Dialog>
}

function GroupListEmpty({ icon, title }: { icon: React.ReactNode; title: string }) { return <Empty className="min-h-28 rounded-none border-0 p-4"><EmptyHeader><EmptyMedia variant="icon">{icon}</EmptyMedia><EmptyTitle>{title}</EmptyTitle></EmptyHeader></Empty> }
function activeMemberCount(group: AccessGroup) { return group.members.filter((member) => member.status === 1).length }
function grantLevel(group: AccessGroup, categoryId: number) { return group.grants.find((grant) => grant.categoryId === categoryId)?.level || 0 }
function levelLabel(level: number, text: Text) { return text((['noGrant', 'read', 'reply', 'createTopics', 'manage'][level] || 'none') as AccessGroupTextKey) }
