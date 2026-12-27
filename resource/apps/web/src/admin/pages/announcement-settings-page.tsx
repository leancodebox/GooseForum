import { useAdminPageLoadError } from '../page-ready'
import { errorMessage } from "../error-message";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { closestCenter, DndContext, KeyboardSensor, PointerSensor, useSensor, useSensors } from "@dnd-kit/core";
import { arrayMove, SortableContext, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import type { AnnouncementConfig, AnnouncementItemConfig, GooseAdminApi } from "@gooseforum/client";
import { markdownFirstLine } from "@gooseforum/markdown";
import { Button } from "@gooseforum/ui/components/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@gooseforum/ui/components/dropdown-menu";
import { Field, FieldLabel } from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { Switch } from "@gooseforum/ui/components/switch";
import { ArrowDown, ArrowUp, Code, Ellipsis, GripVertical, Plus, Save, Trash2 } from "lucide-react";
import { AdminPage } from "../components/admin-page";
import { toast } from "@gooseforum/ui/components/sonner";
import type { ContentSettingsTextKey } from "../content-settings-i18n";
import { AnnouncementMarkdownEditor } from "../components/announcement-markdown-editor";

type Text = (k: ContentSettingsTextKey) => string;
type Form = AnnouncementConfig & { items: AnnouncementItemConfig[] };

function normalize(config: AnnouncementConfig): Form {
  return { ...config, content: "", items: config.items ?? (config.content.trim()
    ? [{ id: "legacy", title: "", content: config.content, enabled: true }] : []) };
}

function announcementLabel(item: AnnouncementItemConfig, text: Text) {
  return item.title.trim() || markdownFirstLine(item.content, 0) || text("announcementUntitled");
}

function SortableAnnouncement({ id, selected, disabled, children, text }: {
  id: string; selected: boolean; disabled: boolean; children: ReactNode; text: Text;
}) {
  const { setNodeRef, transform, transition, isDragging, attributes, listeners } = useSortable({ id, disabled });
  return <div ref={setNodeRef}
    style={{ transform: CSS.Transform.toString(transform), transition, opacity: isDragging ? 0.5 : undefined }}
    className={`flex items-center gap-1 rounded-md p-1 ${selected ? "bg-primary/10 text-primary" : "hover:bg-muted"}`}>
    <Button type="button" variant="ghost" size="icon-xs" title={text("announcementReorder")} className="touch-none cursor-grab shrink-0 text-muted-foreground active:cursor-grabbing" disabled={disabled}
      aria-label={text("announcementReorder")} {...attributes} {...listeners}><GripVertical /></Button>
    {children}
  </div>;
}

export function AnnouncementSettingsPage({ api, text, actionsLabel }: { api: GooseAdminApi; text: Text; actionsLabel: string }) {
  const [form, setForm] = useState<Form>({ enabled: false, content: "", items: [] });
  const [selectedId, setSelectedId] = useState("");
  const [loading, setLoading] = useState(true);
  const reportLoadError = useAdminPageLoadError(loading, toast.error)
  const [saving, setSaving] = useState(false);
  const [uploading, setUploading] = useState(false);
  const tr = useRef(text);
  const disabled = loading || saving || uploading;
  const listRef = useRef<HTMLDivElement>(null);
  const selectedIndex = form.items.findIndex(item => item.id === selectedId);
  const selected = form.items[selectedIndex];
  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }));
  useEffect(() => { tr.current = text; }, [text]);
  const load = useCallback(async () => {
    setLoading(true);
    try {
      const next = normalize(await api.settings.announcement());
      setForm(next);
      setSelectedId(next.items[0]?.id ?? "");
    } catch (reason) {
      reportLoadError(errorMessage(reason, tr.current("loadFailed")));
    } finally { setLoading(false); }
  }, [reportLoadError, api]);
  useEffect(() => { void load(); }, [load]);
  useEffect(() => {
    const list = listRef.current;
    const row = list?.children[selectedIndex];
    if (!list || !(row instanceof HTMLElement)) return;
    const bottom = row.offsetTop + row.offsetHeight;
    if (row.offsetTop < list.scrollTop) list.scrollTop = row.offsetTop;
    else if (bottom > list.scrollTop + list.clientHeight) list.scrollTop = bottom - list.clientHeight;
  }, [selectedId, selectedIndex]);

  function update(id: string, patch: Partial<AnnouncementItemConfig>) {
    setForm(current => ({ ...current, items: current.items.map(item => item.id === id ? { ...item, ...patch } : item) }));
  }
  function add() {
    let timestamp = Date.now();
    while (form.items.some(item => item.id === String(timestamp))) timestamp += 1;
    const item = { id: String(timestamp), title: "", content: "", enabled: true };
    setForm(current => ({ ...current, items: [...current.items, item] }));
    setSelectedId(item.id);
  }
  function remove(index: number) {
    const items = form.items.filter((_, i) => i !== index);
    if (form.items[index].id === selectedId) setSelectedId(items[Math.min(index, items.length - 1)]?.id ?? "");
    setForm(current => ({ ...current, items }));
  }
  function move(from: number, to: number) {
    if (from < 0 || to < 0 || to >= form.items.length || disabled) return;
    setForm(current => ({ ...current, items: arrayMove(current.items, from, to) }));
  }
  async function save() {
    if (disabled) return;
    const empty = form.items.find(item => item.enabled && !item.content.trim());
    if (empty) { setSelectedId(empty.id); toast.error(text("announcementContentRequired")); return; }
    setSaving(true);
    try {
      await api.settings.saveAnnouncement({ enabled: form.enabled, content: "", items: form.items });
      toast.success(text("saved"));
    } catch (reason) { toast.error(errorMessage(reason, text("saveFailed"))); }
    finally { setSaving(false); }
  }

  return <AdminPage spacing="relaxed">
    <header className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b pb-4">
      <h2 className="text-lg font-semibold">{text("announcement")}</h2>
      <p className="order-last basis-full text-xs text-muted-foreground sm:order-none sm:min-w-0 sm:flex-1">{text("announcementOrderHint")}</p>
      <div className="ml-auto flex items-center gap-3">
        <label className="flex items-center gap-2 text-xs text-muted-foreground">
          <span className="hidden sm:inline">{text("announcementEnabled")}</span>
          <Switch aria-label={text("announcementEnabled")} checked={form.enabled} disabled={disabled}
            onCheckedChange={enabled => setForm(current => ({ ...current, enabled }))} />
        </label>
        <Button size="sm" disabled={disabled} onClick={() => void save()}>
          {saving ? <Spinner data-icon="inline-start" /> : <Save data-icon="inline-start" />}{text("save")}
        </Button>
      </div>
    </header>
    <div className="grid min-w-0 gap-5 lg:grid-cols-[clamp(17rem,30%,21rem)_minmax(0,1fr)]">
      <section className="min-w-0 border-b pb-4 lg:border-r lg:border-b-0 lg:pr-5 lg:pb-0" aria-label={text("announcementList")}>
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2"><h3 className="text-sm font-semibold">{text("announcementList")} <span className="ml-1 text-xs font-normal tabular-nums text-muted-foreground">{form.items.length}</span></h3>
          <Button size="sm" variant="outline" disabled={disabled} onClick={add}><Plus data-icon="inline-start" />{text("add")}</Button></div>
        <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={({ active, over }) => {
          if (!over || active.id === over.id) return;
          move(form.items.findIndex(item => item.id === active.id), form.items.findIndex(item => item.id === over.id));
        }}>
          <SortableContext items={form.items.map(item => item.id)} strategy={verticalListSortingStrategy}>
            <div ref={listRef} className="relative max-h-48 space-y-1 overflow-y-auto lg:max-h-[60vh]">
              {form.items.map((item, index) => {
                const label = announcementLabel(item, text);
                return <SortableAnnouncement key={item.id} id={item.id} selected={item.id === selectedId} disabled={disabled} text={text}>
                  <button type="button" disabled={disabled} aria-pressed={item.id === selectedId}
                    aria-label={`${index + 1}. ${label}`} title={label} onClick={() => setSelectedId(item.id)}
                    className="min-w-0 flex-1 truncate rounded-md py-1.5 text-left text-sm font-medium focus-visible:outline-2 focus-visible:outline-ring">
                    {label}
                  </button>
                  <Switch aria-label={`${text("announcementEnabled")} ${index + 1}`} checked={item.enabled} disabled={disabled} onCheckedChange={enabled => update(item.id, { enabled })} />
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button variant="ghost" size="icon-sm" disabled={disabled} title={actionsLabel} aria-label={`${actionsLabel} ${index + 1}`}><Ellipsis /></Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem disabled={index === 0} onSelect={() => move(index, index - 1)}><ArrowUp />{text("announcementMoveUp")}</DropdownMenuItem>
                      <DropdownMenuItem disabled={index === form.items.length - 1} onSelect={() => move(index, index + 1)}><ArrowDown />{text("announcementMoveDown")}</DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem variant="destructive" onSelect={() => remove(index)}><Trash2 />{text("remove")}</DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </SortableAnnouncement>;
              })}
            </div>
          </SortableContext>
        </DndContext>
        {!form.items.length && !loading ? <p className="py-4 text-center text-xs text-muted-foreground">{text("announcementEmpty")}</p> : null}
      </section>
      <section className="min-w-0">
        {selected ? <div className="space-y-4">
          <Field><FieldLabel htmlFor="announcement-title">{text("announcementTitle")}</FieldLabel>
            <Input id="announcement-title" value={selected.title} disabled={disabled} onChange={event => update(selected.id, { title: event.target.value })} /></Field>
          <Field>
            <div className="flex min-h-7 items-center justify-between gap-2"><FieldLabel>{text("announcementContent")}</FieldLabel>
              {!selected.content.trim() && <Button variant="ghost" size="sm" disabled={disabled} onClick={() => update(selected.id, { content: text("exampleContent") })}>
                <Code data-icon="inline-start" />{text("example")}</Button>}
            </div>
            <AnnouncementMarkdownEditor key={selected.id} value={selected.content} disabled={loading || saving} text={text}
              renderPreview={api.settings.previewAnnouncement} onBusyChange={setUploading} onChange={content => update(selected.id, { content })}
              onUploadImage={async file => { const result = await api.pages.uploadImage(file); if (!result.url) throw new Error(text("announcementEditorUploadFailed")); return result.url; }} />
          </Field>
        </div> : <div className="flex min-h-40 flex-col items-center justify-center gap-2 text-center text-sm text-muted-foreground">
          {loading ? <Spinner /> : <><p>{text("announcementEmptyHint")}</p><Button variant="outline" size="sm" onClick={add}><Plus />{text("announcementAdd")}</Button></>}
        </div>}
      </section>
    </div>
  </AdminPage>;
}
