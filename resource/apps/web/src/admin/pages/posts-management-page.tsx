import { avatarInitial } from "@gooseforum/ui/lib/avatar-initial";
import { errorMessage } from '../error-message'
import { useLatestRequest } from '@gooseforum/runtime'
import { AdminPage } from '../components/admin-page'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { AdminCategory, AdminTopic, GooseAdminApi, ReviewBatchItem, ReviewBatchResult, ReviewPost, TopicSource } from '@gooseforum/client'
import { Avatar, AvatarFallback, AvatarImage } from '@gooseforum/ui/components/avatar'
import { Badge } from '@gooseforum/ui/components/badge'
import { Button } from '@gooseforum/ui/components/button'
import { Checkbox } from '@gooseforum/ui/components/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@gooseforum/ui/components/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@gooseforum/ui/components/dropdown-menu'
import { Empty, EmptyHeader, EmptyMedia, EmptyTitle } from '@gooseforum/ui/components/empty'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@gooseforum/ui/components/field'
import { Input } from '@gooseforum/ui/components/input'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@gooseforum/ui/components/select'
import { Spinner } from '@gooseforum/ui/components/spinner'
import { Tabs, TabsList, TabsTrigger } from '@gooseforum/ui/components/tabs'
import { Ban, ChevronLeft, ChevronRight, Eye, Heart, MessageSquare, X, FileText, MoreHorizontal, Pin, RefreshCw, Search, Tags, Trash2, Undo2 } from 'lucide-react'
import { toast } from '@gooseforum/ui/components/sonner'
import type { PostTextKey } from '../posts-i18n'
import { loadPosts, postsQuery, useAdminListQuery, type PostsPageData } from '../list-data'

type Text = (key: PostTextKey) => string
type ReviewAction = 'approve' | 'reject' | 'recheck'
type ReviewBatchAction = ReviewAction

export function PostsManagementPage({ api, text, initialData, onUrlChange }: { api: GooseAdminApi; text: Text; initialData?: PostsPageData; onUrlChange?: (url: string) => void }) {
  const [query, updateQuery] = useAdminListQuery('/admin/posts', initialData?.query || postsQuery(window.location.search), onUrlChange)
  const { kind, moderationStatus, categoryId, search: appliedSearch } = query
  const [displayed, setDisplayed] = useState(() => initialData && ({ query, result: initialData.result }))
  const { page, pageSize } = displayed?.query ?? query
  const rows = displayed?.result.list ?? []
  const hasNext = displayed?.result.hasNext
  const clearSelection = () => setSelected([])
  const setKind = (value: 'topic' | 'post') => { clearSelection(); updateQuery({ kind: value }) }
  const setModerationStatus = (value: string) => { clearSelection(); updateQuery({ moderationStatus: value }) }
  const setCategoryId = (value: string) => { clearSelection(); updateQuery({ categoryId: value }) }
  const setPage = (value: number) => { clearSelection(); updateQuery({ page: value }) }
  const setPageSize = (value: number) => { clearSelection(); updateQuery({ pageSize: value }) }
  const setAppliedSearch = (value: string) => { clearSelection(); updateQuery({ search: value }) }
  const [categories, setCategories] = useState(initialData?.categories)
  const [search, setSearch] = useState(appliedSearch)
  const [loading, setLoading] = useState(!initialData)
  const preparedQuery = useRef(initialData ? query : undefined)
  const [error, setError] = useState('')
  const [categoryTopic, setCategoryTopic] = useState<AdminTopic | null>(null)
  const [pinTopic, setPinTopic] = useState<AdminTopic | null>(null)
  const [sourceTopic, setSourceTopic] = useState<AdminTopic | null>(null)
  const [reviewReply, setReviewReply] = useState<ReviewPost | null>(null)
  const [processTopic, setProcessTopic] = useState<AdminTopic | null>(null)
  const [deleteTopic, setDeleteTopic] = useState<AdminTopic | null>(null)
  const [selected, setSelected] = useState<ReviewBatchItem[]>([])
  const [batchAction, setBatchAction] = useState<ReviewBatchAction | null>(null)
  const beginPostsRequest = useLatestRequest();
  const beginCategoryRequest = useLatestRequest();

  useEffect(() => {
    if (categories !== undefined) return
    const isCurrent = beginCategoryRequest()
    void api.categories.list()
      .then(items => { if (isCurrent()) setCategories(items) })
      .catch(() => { if (isCurrent()) setCategories(null) })
  }, [api, categories, beginCategoryRequest])

  const load = useCallback(async (retry: ReviewBatchItem[] = []) => {
    const isCurrent = beginPostsRequest()
    setSelected([])
    setLoading(true); setError('')
    try {
      const result = await loadPosts(api, query)
      if (!isCurrent()) return
      if (retry.length) {
        setSelected(retry.filter(item => result.list?.some(row => row.id === item.id && row.moderationVersion === item.version && !('deleted' in row && row.deleted))))
      }
      setDisplayed({ query, result })
    } catch (reason) {
      if (isCurrent()) setError(errorMessage(reason, text('loadFailed')))
    } finally {
      if (isCurrent()) setLoading(false)
    }
  }, [api, beginPostsRequest, query, text])

  useEffect(() => {
    if (preparedQuery.current === query) return
    preparedQuery.current = undefined
    void load()
  }, [load, query])
  const visibleCount = rows.length
  const rangeStart = visibleCount ? (page - 1) * pageSize + 1 : 0
  const rangeEnd = visibleCount ? rangeStart + visibleCount - 1 : 0
  function toggleSelected(item: ReviewBatchItem) {
    setSelected((current) => current.some((value) => value.id === item.id) ? current.filter((value) => value.id !== item.id) : [...current, item])
  }
  async function submitBatch(result: ReviewBatchResult) {
    const failed = result.items.filter((item) => !item.success).map((item) => item.id)
    if (failed.length) toast.warning(`${text('batchPartial')} (${failed.join(', ')})`)
    else toast.success(text('batchSaved'))
    setBatchAction(null)
    const failedSelection = selected.filter((item) => failed.includes(item.id))
    await load(failedSelection)
  }

  const stale = loading || displayed?.query !== query || !!error
  const selectable = rows.filter(row => !('deleted' in row) || !row.deleted)
  const selectedIds = new Set(selected.map(item => item.id))
  const checked = selectable.filter(row => selectedIds.has(row.id))
  const disabled = stale || !checked.length

  return <AdminPage className="min-w-0 @container">
    <header className="flex flex-wrap items-center gap-4">
      <h2 className="text-lg font-semibold">{text('title')}</h2>
      <Tabs value={kind} onValueChange={value => { setKind(value as 'topic' | 'post'); setPage(1) }}>
        <TabsList aria-label={text('title')}>
          <TabsTrigger value="topic">{text('topics')}</TabsTrigger>
          <TabsTrigger value="post">{text('replies')}</TabsTrigger>
        </TabsList>
      </Tabs>
      <Button variant="ghost" className="ml-auto" size="icon-sm" aria-label={text('refresh')} title={text('refresh')} disabled={loading} onClick={() => void load()}>
        <RefreshCw className={loading ? 'animate-spin' : undefined} />
      </Button>
    </header>
    <div className="flex flex-wrap items-center gap-2">
      <form className="flex min-w-0 flex-1 basis-full gap-1 @2xl:basis-60 @2xl:max-w-md" onSubmit={event => { event.preventDefault(); setAppliedSearch(search.trim()); setPage(1) }}>
        <div className="relative min-w-0 flex-1">
          <Input value={search} onChange={event => setSearch(event.target.value)} className="h-8 pr-9" placeholder={text('search')} aria-label={text('search')} />
          {appliedSearch && <Button type="button" className="absolute right-0 top-0" variant="ghost" size="icon-sm" aria-label={text('clear')} onClick={() => { setSearch(''); setAppliedSearch(''); setPage(1) }}><X /></Button>}
        </div>
        <Button type="submit" variant="outline" size="icon" aria-label={text('searchAction')} title={text('searchAction')}><Search /></Button>
      </form>
      {kind === 'topic' && (categories === null ?
        <div role="alert" className="flex items-center gap-2 text-sm text-destructive">
          {text('categoryLoadFailed')}
          <Button variant="outline" size="icon-sm" title={text('refresh')} aria-label={text('refresh')} onClick={() => setCategories(undefined)}><RefreshCw /></Button>
        </div> : categories === undefined ? <Spinner /> : <FilterSelect value={categoryId} label={text('allCategories')} onChange={value => { setCategoryId(value); setPage(1) }} options={[['all', text('allCategories')], ...categories.map(category => [String(category.id), category.category] as [string, string])]} />)}
      <FilterSelect value={moderationStatus} label={text('allReviews')} onChange={value => { setModerationStatus(value); setPage(1) }} options={[['all', text('allReviews')], ['pending', text('pending')], ['approved', text('approved')], ['rejected', text('rejected')], ['none', text('none')]]} />
    </div>
    <section className="min-w-0">
      <div className="sticky top-0 z-10 flex flex-wrap items-center gap-2 border-y bg-background px-2 py-2 text-xs">
        <label className="mr-auto flex items-center gap-2 text-muted-foreground tabular-nums" title={text('selectedPageOnly')}>
          <Checkbox aria-label={text('selectAll')} disabled={stale || !selectable.length}
            checked={checked.length ? checked.length === selectable.length || 'indeterminate' : false}
            onCheckedChange={all => setSelected(all ? selectable.map(row => ({ id: row.id, version: row.moderationVersion })) : [])} />
          <span aria-live="polite">{text('selected')} <span className="inline-block min-w-[2ch] text-left">{checked.length}</span></span>
        </label>
        <div className="flex flex-wrap gap-1">
          <Button size="sm" disabled={disabled || checked.every(row => row.moderationStatus === 'approved')} onClick={() => setBatchAction('approve')}>{text('approve')}</Button>
          <Button size="sm" variant="destructive" disabled={disabled || checked.every(row => ['rejected','denied'].includes(row.moderationStatus))} onClick={() => setBatchAction('reject')}>{text('reject')}</Button>
          <Button size="sm" variant="outline" disabled={disabled} onClick={() => setBatchAction('recheck')}>{text('recheck')}</Button>
        </div>
      </div>
      {error && <p role="alert" className="py-2 text-sm text-destructive">{error}</p>}
      {!displayed && loading && <div role="status" aria-label={text('loading')} className="divide-y">
        {Array.from({ length: 6 }, (_, i) => <div key={i} className="flex h-15 animate-pulse items-center gap-4 px-2">
          <span className="size-4 rounded bg-muted" /><span className="h-4 w-2/5 rounded bg-muted" /><span className="ml-auto h-4 w-1/4 rounded bg-muted" />
        </div>)}
      </div>}
      {displayed && !visibleCount && !error && <ContentEmpty icon={<Search />} title={text('empty')} />}
      {displayed && !!visibleCount && <div aria-busy={loading} inert={stale}>
        <ContentList rows={rows} categories={categories ?? []} selectedIds={selectedIds} text={text} onToggleSelected={toggleSelected}
          onReview={setReviewReply} onSource={setSourceTopic} onCategories={categories ? setCategoryTopic : undefined} onPin={setPinTopic} onProcess={setProcessTopic} onDelete={setDeleteTopic} />
      </div>}
      {displayed && <footer className="flex flex-wrap items-center gap-2 border-t py-3 text-xs tabular-nums text-muted-foreground">
        <Select value={String(pageSize)} onValueChange={value => { setPageSize(Number(value)); setPage(1) }}>
          <SelectTrigger size="sm" className="w-18" aria-label={text('page')}><SelectValue /></SelectTrigger>
          <SelectContent>{[10,20,50].map(size => <SelectItem key={size} value={String(size)}>{size}</SelectItem>)}</SelectContent>
        </Select>
        <span className="mr-auto">{rangeStart}-{rangeEnd}</span>
        <Button size="icon-sm" variant="outline" title={text('previous')} aria-label={text('previous')} disabled={page <= 1 || stale} onClick={() => setPage(page-1)}><ChevronLeft /></Button>
        <span className="min-w-5 text-center">{page}</span>
        <Button size="icon-sm" variant="outline" title={text('next')} aria-label={text('next')} disabled={!hasNext || stale} onClick={() => setPage(page+1)}><ChevronRight /></Button>
      </footer>}
    </section>
    <CategoryDialog topic={categoryTopic} categories={categories ?? []} api={api} text={text} onClose={() => setCategoryTopic(null)} onSaved={load} />
    <PinDialog topic={pinTopic} api={api} text={text} onClose={() => setPinTopic(null)} onSaved={load} />
    <SourceDialog topic={sourceTopic} api={api} text={text} onClose={() => setSourceTopic(null)} onSaved={load} />
    <ReviewReplyDialog reply={reviewReply} api={api} text={text} onClose={() => setReviewReply(null)} onSaved={load} />
    <BatchReviewDialog key={batchAction || 'closed'} kind={kind} action={batchAction} selected={selected} api={api} text={text} onClose={() => setBatchAction(null)} onDone={submitBatch} />
    <TopicActionDialog topic={processTopic} mode="process" api={api} text={text} onClose={() => setProcessTopic(null)} onSaved={load} />
    <TopicActionDialog topic={deleteTopic} mode="delete" api={api} text={text} onClose={() => setDeleteTopic(null)} onSaved={load} />
  </AdminPage>
}

function ContentList({ rows, onReview, categories, selectedIds, text, onToggleSelected, onSource, onCategories, onPin, onProcess, onDelete }: { rows: (AdminTopic | ReviewPost)[]; onReview(reply: ReviewPost): void; categories: AdminCategory[]; selectedIds: Set<number>; text: Text; onToggleSelected(item: ReviewBatchItem): void; onSource(topic: AdminTopic): void; onCategories?(topic: AdminTopic): void; onPin(topic: AdminTopic): void; onProcess(topic: AdminTopic): void; onDelete(topic: AdminTopic): void }) {
  const categoryMap = useMemo(() => new Map(categories.map((category) => [category.id, category])), [categories])
  const replies = 'postNo' in rows[0]
  const layout = 'grid items-center gap-x-2 px-2 grid-cols-[1rem_minmax(0,1fr)_auto] @4xl:grid-cols-[1rem_minmax(0,1fr)_8rem_11rem_7rem_5rem_4rem]'
  return <div className="divide-y">
    <div className={layout + ' hidden h-9 bg-muted/30 text-xs font-medium text-muted-foreground @4xl:grid'}>
      <span /><span>{text(replies ? 'replies' : 'topic')}</span><span>{text('author')}</span><span>{text(replies ? 'floor' : 'activity')}</span>
      <span>{text('createdAt')}</span><span className="text-center">{text('status')}</span><span className="text-right">{text('actions')}</span>
    </div>
    {rows.map(topic => <article key={(replies ? 'post-' : 'topic-') + topic.id} data-selected={selectedIds.has(topic.id)} className={layout + ' gap-y-1.5 py-2.5 hover:bg-muted/30 data-[selected=true]:bg-primary/5'}>
      <Checkbox aria-label={text('select') + ' ' + ('postNo' in topic ? topic.topicTitle + ' #' + topic.postNo : topic.title)} checked={selectedIds.has(topic.id)} disabled={'deleted' in topic && topic.deleted}
        onCheckedChange={() => onToggleSelected({ id: topic.id, version: topic.moderationVersion })} />
      {'postNo' in topic ? <div className="min-w-0">
        <button className="block w-full cursor-pointer truncate text-left text-sm font-medium hover:underline" onClick={() => onReview(topic)}>{topic.content.trim() || text('sourceEmpty')}</button>
        <a href={'/p/post/' + topic.topicId} target="_blank" rel="noreferrer" className="mt-1 block truncate text-xs text-muted-foreground hover:underline">{topic.topicTitle}</a>
      </div> : <div className="min-w-0">
        <a href={'/p/post/' + topic.id} target="_blank" rel="noreferrer" title={topic.title} className="line-clamp-2 wrap-anywhere text-sm font-medium @4xl:block @4xl:truncate hover:underline">{topic.title}</a>
        <div className="mt-1 flex items-center gap-2 text-xs text-muted-foreground">
          {topic.pinWeight > 0 && <span title={text('pinTitle') + ' ' + topic.pinWeight}><Pin className="size-3" aria-label={text('pin')} /></span>}
          {topic.categoryId?.length ? topic.categoryId.map(id => {
            const category = categoryMap.get(id)
            return <span key={id} className="flex min-w-0 items-center gap-1" title={category?.category || text('unknownCategory') + ' ' + id}>
              <span className="size-1.5 shrink-0 rounded-full" style={{ backgroundColor: category?.color || 'var(--muted-foreground)' }} />
              <span className="truncate">{category?.category || id}</span>
            </span>
          }) : text('noCategory')}
        </div>
      </div>}
      <div className="col-start-2 min-w-0 @4xl:col-start-auto"><Author topic={topic} /></div>
      <div className="col-start-2 flex flex-wrap gap-x-2 text-xs tabular-nums text-muted-foreground @4xl:col-start-auto">
        {'postNo' in topic ? <span>#{topic.postNo}</span> : <>
        <span className="flex items-center gap-1" title={text('views')}><Eye className="size-3.5" aria-label={text('views')} />{topic.viewCount}</span>
        <span className="flex items-center gap-1" title={text('repliesCount')}><MessageSquare className="size-3.5" aria-label={text('repliesCount')} />{topic.replyCount}</span>
        <span className="flex items-center gap-1" title={text('likes')}><Heart className="size-3.5" aria-label={text('likes')} />{topic.likeCount}</span>
        </>}
      </div>
      <time className="col-start-3 row-start-2 text-right text-xs text-muted-foreground tabular-nums @4xl:col-start-auto @4xl:row-start-auto @4xl:text-left" title={topic.createdAt}>{datePart(topic.createdAt)}</time>
      <div className="col-start-3 row-start-1 text-right @4xl:col-start-auto @4xl:row-start-auto @4xl:text-center"><StatusBadge topic={topic} text={text} /></div>
      {'postNo' in topic ? <Button variant="ghost" size="icon-sm" className="ml-auto" title={text('openReview')} onClick={() => onReview(topic)}><FileText /></Button> : <TopicActions topic={topic} text={text} onSource={() => onSource(topic)} onCategories={onCategories && (() => onCategories(topic))} onPin={() => onPin(topic)} onProcess={() => onProcess(topic)} onDelete={() => onDelete(topic)} />}
    </article>)}
  </div>
}

function Author({ topic }: { topic: AdminTopic | ReviewPost }) { return <div className="flex min-w-0 flex-1 items-center gap-2"><Avatar className="size-7"><AvatarImage src={topic.userAvatarUrl || undefined} alt={topic.username} /><AvatarFallback userId={topic.userId}>{avatarInitial(topic.nickname, topic.username)}</AvatarFallback></Avatar><a href={`/u/${topic.userId}`} target="_blank" rel="noreferrer" className="truncate text-[13px] hover:text-primary hover:underline">{topic.username || 'UID ' + topic.userId}</a></div> }
function StatusBadge({ topic, text }: { topic: AdminTopic | ReviewPost; text: Text }) {
  const rejected = ['rejected','denied'].includes(topic.moderationStatus)
  const pending = topic.moderationStatus === 'pending'
  const deleted = 'deleted' in topic && topic.deleted
  const hiddenByReview = 'postNo' in topic && (rejected || pending)
  const label = deleted ? text('deleted') : topic.processStatus === 1 && !hiddenByReview ? text('inactive') :
    rejected || pending || 'postNo' in topic ? reviewLabel(topic.moderationStatus, text) : topic.topicStatus === 1 ? text('active') : text('inactive')
  return <Badge title={topic.moderationReason || undefined} variant={deleted || rejected ? 'destructive' : pending ? 'outline' : 'secondary'}>{label}</Badge>
}
function TopicActions({ topic, text, onSource, onCategories, onPin, onProcess, onDelete }: { topic: AdminTopic; text: Text; onSource(): void; onCategories?(): void; onPin(): void; onProcess(): void; onDelete(): void }) { return <div className="ml-auto flex justify-end"><Button variant="ghost" size="icon-sm" title={text('openReview')} onClick={onSource}><FileText /></Button>{!topic.deleted ? <DropdownMenu><DropdownMenuTrigger asChild><Button variant="ghost" size="icon-sm" title={text('actions')}><MoreHorizontal /></Button></DropdownMenuTrigger><DropdownMenuContent align="end"><DropdownMenuGroup><DropdownMenuItem disabled={!onCategories} onSelect={onCategories}><Tags />{text('editCategories')}</DropdownMenuItem><DropdownMenuItem onSelect={onPin}><Pin />{text('editPin')}</DropdownMenuItem></DropdownMenuGroup><DropdownMenuSeparator /><DropdownMenuGroup><DropdownMenuItem variant={topic.processStatus === 1 ? 'default' : 'destructive'} onSelect={onProcess}>{topic.processStatus === 1 ? <Undo2 /> : <Ban />}{topic.processStatus === 1 ? text('restore') : text('disable')}</DropdownMenuItem><DropdownMenuItem variant="destructive" onSelect={onDelete}><Trash2 />{text('delete')}</DropdownMenuItem></DropdownMenuGroup></DropdownMenuContent></DropdownMenu> : null}</div> }

function BatchReviewDialog({ kind, action, selected, api, text, onClose, onDone }: { kind: 'topic' | 'post'; action: ReviewBatchAction | null; selected: ReviewBatchItem[]; api: GooseAdminApi; text: Text; onClose(): void; onDone(result: ReviewBatchResult): Promise<void> }) {
  const [reason, setReason] = useState('')
  const [saving, setSaving] = useState(false)
  async function submit() {
    if (!action || !reason.trim() || !selected.length) return
    setSaving(true)
    try {
      const result = await api.topics.reviewBatch(kind, { items: selected, action, reason: reason.trim() })
      await onDone(result)
    } catch (error) {
      toast.error(errorMessage(error, text('batchFailed')))
    } finally {
      setSaving(false)
    }
  }
  return <Dialog open={Boolean(action && selected.length)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent><DialogHeader><DialogTitle>{text('batchReviewTitle')}</DialogTitle><DialogDescription>{text('batchReviewHint')} {selected.length}</DialogDescription></DialogHeader><Input autoFocus value={reason} maxLength={300} onChange={(event) => setReason(event.target.value)} placeholder={text('reviewReason')} /><DialogFooter><Button variant="outline" disabled={saving} onClick={onClose}>{text('cancel')}</Button><Button variant={action === 'reject' ? 'destructive' : 'default'} disabled={saving || !reason.trim()} onClick={() => void submit()}>{saving ? <Spinner data-icon="inline-start" /> : null}{text(action || 'approve')}</Button></DialogFooter></DialogContent></Dialog>
}

function CategoryDialog({ topic, categories, api, text, onClose, onSaved }: { topic: AdminTopic | null; categories: AdminCategory[]; api: GooseAdminApi; text: Text; onClose(): void; onSaved(): Promise<void> }) {
  const [selected, setSelected] = useState<number[]>([]); const [pending, setPending] = useState<number[] | null>(null); const [saving, setSaving] = useState(false)
  const categoryMap = useMemo(() => new Map(categories.map((category) => [category.id, category])), [categories])
  const options = useMemo(() => [...categories, ...selected.filter((id) => !categoryMap.has(id)).map((id) => ({ id, category: `${text('unknownCategory')} ${id}`, color: 'var(--muted-foreground)' }))], [categories, categoryMap, selected, text])
  useEffect(() => { if (topic) { setSelected([...(topic.categoryId || [])]); setPending(null) } }, [topic])
  function toggle(id: number) {
    if (selected.includes(id)) { setSelected(selected.filter((value) => value !== id)); return }
    if (selected.length >= 3) { toast.warning(text('categoryLimit')); return }
    setSelected([...selected, id])
  }
  async function persist(ids: number[]) { if (!topic) return; setSaving(true); try { await api.topics.setCategories(topic.id, ids); toast.success(text('saved')); onClose(); await onSaved() } catch (reason) { toast.error(errorMessage(reason, text('loadFailed'))) } finally { setSaving(false) } }
  function save() { const valid = selected.filter((id) => categoryMap.has(id)); if (!valid.length) { toast.warning(text('categoryRequired')); return } if (topic?.categoryId?.[0] !== valid[0]) setPending(valid); else void persist(valid) }
  return <><Dialog open={Boolean(topic)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent className="sm:max-w-xl"><DialogHeader><DialogTitle>{text('categoryTitle')}</DialogTitle><DialogDescription>{text('categoryHint')} {topic?.title}</DialogDescription></DialogHeader><div className="flex max-h-[46vh] flex-wrap gap-1.5 overflow-y-auto">{options.map((category) => <Button key={category.id} type="button" variant="ghost" data-current={selected.includes(category.id)} onClick={() => toggle(category.id)} className="h-auto max-w-full border px-2.5 py-1.5 font-normal data-[current=true]:border-primary data-[current=true]:bg-primary/10 data-[current=true]:text-primary"><span className="size-2 rounded-[3px]" style={{ backgroundColor: category.color || 'var(--muted-foreground)' }} />{category.category}{selected[0] === category.id ? <Badge variant="secondary">{text('mainCategory')}</Badge> : null}</Button>)}</div><DialogFooter><Button variant="outline" disabled={saving} onClick={onClose}>{text('cancel')}</Button><Button disabled={saving} onClick={save}>{saving ? <Spinner data-icon="inline-start" /> : null}{text('save')}</Button></DialogFooter></DialogContent></Dialog><Dialog open={Boolean(pending)} onOpenChange={(open) => !open && setPending(null)}><DialogContent><DialogHeader><DialogTitle>{text('mainCategoryChange')}</DialogTitle><DialogDescription>{text('mainCategoryChangeHint')} {categoryMap.get(topic?.categoryId?.[0] || 0)?.category || '—'} → {categoryMap.get(pending?.[0] || 0)?.category || '—'}</DialogDescription></DialogHeader><DialogFooter><Button variant="outline" onClick={() => setPending(null)}>{text('cancel')}</Button><Button onClick={() => { const ids = pending; setPending(null); if (ids) void persist(ids) }}>{text('confirm')}</Button></DialogFooter></DialogContent></Dialog></>
}

function PinDialog({ topic, api, text, onClose, onSaved }: { topic: AdminTopic | null; api: GooseAdminApi; text: Text; onClose(): void; onSaved(): Promise<void> }) { const [weight, setWeight] = useState(0); const [saving, setSaving] = useState(false); useEffect(() => { if (topic) setWeight(topic.pinWeight || 0) }, [topic]); async function save() { if (!topic) return; setSaving(true); try { await api.topics.setPin(topic.id, Math.max(0, Math.trunc(weight || 0))); toast.success(text('saved')); onClose(); await onSaved() } catch (reason) { toast.error(errorMessage(reason, text('loadFailed'))) } finally { setSaving(false) } } return <Dialog open={Boolean(topic)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent><DialogHeader><DialogTitle>{text('pinTitle')}</DialogTitle><DialogDescription>{topic?.title}</DialogDescription></DialogHeader><FieldGroup><Field><FieldLabel>{text('pinTitle')}</FieldLabel><Input type="number" min={0} max={1_000_000} value={weight} onChange={(event) => setWeight(Number(event.target.value) || 0)} /><FieldDescription>{text('pinHint')}</FieldDescription></Field></FieldGroup><DialogFooter><Button variant="outline" onClick={onClose}>{text('cancel')}</Button><Button disabled={saving} onClick={() => void save()}>{saving ? <Spinner data-icon="inline-start" /> : null}{text('save')}</Button></DialogFooter></DialogContent></Dialog> }

function SourceDialog({ topic, api, text, onClose, onSaved }: { topic: AdminTopic | null; api: GooseAdminApi; text: Text; onClose(): void; onSaved(): Promise<void> }) { const [source, setSource] = useState<TopicSource | null>(null); const [reason, setReason] = useState(''); const [loading, setLoading] = useState(false); const [saving, setSaving] = useState(false); const textRef = useRef(text); const beginSourceRequest = useLatestRequest(); useEffect(() => { textRef.current = text }, [text]); useEffect(() => { const isCurrent = beginSourceRequest(); if (!topic) return; setSource(null); setReason(''); setLoading(true); void api.topics.source(topic.id).then((value) => { if (isCurrent()) setSource(value) }).catch((error) => toast.error(errorMessage(error, textRef.current('loadFailed')))).finally(() => { if (isCurrent()) setLoading(false) }); }, [api, topic, beginSourceRequest]); async function review(action: ReviewAction) { if (!source || !reason.trim()) return; setSaving(true); try { await api.topics.review('topic', { id: source.id, version: source.moderationVersion, action, reason: reason.trim() }); toast.success(text('reviewSaved')); onClose(); await onSaved() } catch (error) { toast.error(errorMessage(error, text('loadFailed'))) } finally { setSaving(false) } } async function copy() { if (!source?.content) return; try { await navigator.clipboard.writeText(source.content); toast.success(text('copied')) } catch { toast.error(text('loadFailed')) } } const reviewable = source && (source.topicStatus === 1 || ['rejected', 'pending', 'denied'].includes(source.moderationStatus)); return <Dialog open={Boolean(topic)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent className="sm:max-w-3xl"><DialogHeader><DialogTitle>{text('openReview')}</DialogTitle><DialogDescription>{topic?.title}</DialogDescription></DialogHeader><pre className="max-h-[50vh] overflow-auto whitespace-pre-wrap break-words rounded-lg border bg-muted/20 p-3 text-sm leading-6">{loading ? text('loading') : source?.content || text('sourceEmpty')}</pre>{source && !loading ? <div className="flex flex-col gap-1 text-sm"><p>{reviewLabel(source.moderationStatus, text)} · {source.moderatedAt || '—'}</p>{source.moderationReason ? <p className="text-muted-foreground">{source.moderationReason}</p> : null}</div> : null}{reviewable ? <div className="flex flex-col gap-2"><Input value={reason} maxLength={300} onChange={(event) => setReason(event.target.value)} placeholder={text('reviewReason')} /><div className="flex flex-wrap gap-1.5"><Button disabled={saving || !reason.trim()} onClick={() => void review('approve')}>{text('approve')}</Button><Button variant="destructive" disabled={saving || !reason.trim()} onClick={() => void review('reject')}>{text('reject')}</Button><Button variant="outline" disabled={saving || !reason.trim()} onClick={() => void review('recheck')}>{text('recheck')}</Button></div></div> : null}<DialogFooter><Button variant="outline" onClick={onClose}>{text('close')}</Button><Button disabled={!source?.content} onClick={() => void copy()}>{text('copy')}</Button></DialogFooter></DialogContent></Dialog> }

function ReviewReplyDialog({ reply, api, text, onClose, onSaved }: { reply: ReviewPost | null; api: GooseAdminApi; text: Text; onClose(): void; onSaved(): Promise<void> }) { const [reason, setReason] = useState(''); const [saving, setSaving] = useState(false); useEffect(() => { if (reply) setReason('') }, [reply]); async function review(action: ReviewAction) { if (!reply || !reason.trim()) return; setSaving(true); try { await api.topics.review('post', { id: reply.id, version: reply.moderationVersion, action, reason: reason.trim() }); toast.success(text('reviewSaved')); onClose(); await onSaved() } catch (error) { toast.error(errorMessage(error, text('loadFailed'))) } finally { setSaving(false) } } return <Dialog open={Boolean(reply)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent className="sm:max-w-3xl"><DialogHeader><DialogTitle>{text('replies')}</DialogTitle><DialogDescription>{reply?.topicTitle} · #{reply?.postNo}</DialogDescription></DialogHeader><pre className="max-h-[45vh] overflow-auto whitespace-pre-wrap break-words rounded-lg border p-3 text-sm">{reply?.content}</pre>{reply?.moderationReason ? <p className="text-sm text-muted-foreground">{reply.moderationReason}</p> : null}<Input value={reason} maxLength={300} onChange={(event) => setReason(event.target.value)} placeholder={text('reviewReason')} /><DialogFooter><Button disabled={saving || !reason.trim()} onClick={() => void review('approve')}>{text('approve')}</Button><Button variant="destructive" disabled={saving || !reason.trim()} onClick={() => void review('reject')}>{text('reject')}</Button><Button variant="outline" disabled={saving || !reason.trim()} onClick={() => void review('recheck')}>{text('recheck')}</Button></DialogFooter></DialogContent></Dialog> }

function TopicActionDialog({ topic, mode, api, text, onClose, onSaved }: { topic: AdminTopic | null; mode: 'process' | 'delete'; api: GooseAdminApi; text: Text; onClose(): void; onSaved(): Promise<void> }) { const [saving, setSaving] = useState(false); const restoring = topic?.processStatus === 1; async function confirm() { if (!topic) return; setSaving(true); try { if (mode === 'delete') await api.topics.delete(topic.id); else await api.topics.setProcessStatus(topic.id, restoring ? 0 : 1); toast.success(text('saved')); onClose(); await onSaved() } catch (error) { toast.error(errorMessage(error, text('loadFailed'))) } finally { setSaving(false) } } const title = mode === 'delete' ? text('deleteTitle') : restoring ? text('actionRestoreTitle') : text('actionDisableTitle'); const description = mode === 'delete' ? text('deleteHint') : restoring ? text('actionRestoreHint') : text('actionDisableHint'); return <Dialog open={Boolean(topic)} onOpenChange={(open) => !open && !saving && onClose()}><DialogContent><DialogHeader><DialogTitle>{title}</DialogTitle><DialogDescription>{description} {topic?.title}</DialogDescription></DialogHeader><DialogFooter><Button variant="outline" disabled={saving} onClick={onClose}>{text('cancel')}</Button><Button variant={mode === 'delete' || !restoring ? 'destructive' : 'default'} disabled={saving} onClick={() => void confirm()}>{saving ? <Spinner data-icon="inline-start" /> : null}{text('confirm')}</Button></DialogFooter></DialogContent></Dialog> }

function FilterSelect({ value, label, options, onChange }: { value: string; label: string; options: [string, string][]; onChange(value: string): void }) { return <Select value={value} onValueChange={onChange}><SelectTrigger aria-label={label} size="sm" className="min-w-0 max-w-full flex-1 @2xl:max-w-48"><SelectValue /></SelectTrigger><SelectContent><SelectGroup>{options.map(([option, title]) => <SelectItem key={option} value={option}>{title}</SelectItem>)}</SelectGroup></SelectContent></Select> }
function ContentEmpty({ icon, title }: { icon: React.ReactNode; title: string }) { return <Empty className="min-h-32 rounded-none border-0"><EmptyHeader><EmptyMedia variant="icon">{icon}</EmptyMedia><EmptyTitle>{title}</EmptyTitle></EmptyHeader></Empty> }
function reviewLabel(status: string, text: Text) { if (status === 'pending') return text('pending'); if (status === 'approved') return text('approved'); if (status === 'rejected' || status === 'denied') return text('rejected'); return text('none') }
function datePart(value?: string) { return value ? value.replace('T', ' ').replace(/\.\d+/, '').slice(0, 16) : '—' }
