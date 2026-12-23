import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type {
  PublishCategoryPayload,
  PublishPageProps,
  LayoutPayload,
} from "@gooseforum/client";
import { Check, Crown, ListChecks, Lock, Save, Send, X } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Alert, AlertDescription } from "@gooseforum/ui/components/alert";
import { Button } from "@gooseforum/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@gooseforum/ui/components/dialog";
import {
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldSet,
  FieldLegend,
} from "@gooseforum/ui/components/field";
import { Input } from "@gooseforum/ui/components/input";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { cn } from "@gooseforum/ui/lib/utils";
import { GooseLink, useGooseRuntime } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import { MarkdownComposer } from "../editor/markdown-composer";
import { ComposerWindow } from "../editor/composer-window";
import { CategoryPicker } from "../editor/category-picker";
import { PageHeader } from "../layout/page-header";
import { SitePanel } from "../layout/site-panel";
import { registerLogoutGuard } from "@gooseforum/runtime/account";
import { useConfirmation } from "@gooseforum/ui/components/confirm-dialog";
import { LocalDraftPanel } from "../drafts/local-draft-panel";
import { clearAccountDrafts, draftOwner, draftFingerprint, type DraftValues, type LocalDraft } from "@gooseforum/runtime/local-draft-store";
import { GooseClientError } from "@gooseforum/client";
import { useLocalDraft } from "../drafts/use-local-draft";

interface PublishDockControls {
  hidden: boolean;
  minimized: boolean;
  onMinimize(): void;
  onClose(): void;
}

export function PublishPageView({ page, layout, dock }: {
  page: PublishPageProps;
  layout?: LayoutPayload;
  dock?: PublishDockControls;
}) {
  const [expanded, setExpanded] = useState(false);
  const { t } = useTranslation("site.publish");
  const runtime = useGooseRuntime();
  const serverError = useServerErrorMessage();
  const [attachments, setAttachments] = useState(page.topic.attachments || []);
  const [fileBusy, setFileBusy] = useState(false);
  const [imageBusy, setImageBusy] = useState(false);
  const attachmentBusy = fileBusy || imageBusy;
  const [version, setVersion] = useState(page.topic.version);
  const [title, setTitle] = useState(page.topic.title || "");
  const [content, setContent] = useState(page.topic.content || "");
  const [categoryIds, setCategoryIds] = useState(page.topic.categoryIds || []);
  const [topicId, setTopicId] = useState(page.topicId);
  const sourceVersion = 1 as const;
  const [base, setBase] = useState<DraftValues>(() => ({ attachments: page.topic.attachments || [], version: page.topic.version, title: page.topic.title || "", content: page.topic.content || "", categoryIds: page.topic.categoryIds || [], replyTargetId: 0, sourceVersion: 1 }));
  const values = useMemo(() => ({ attachments, version, title, content, categoryIds, replyTargetId: 0, sourceVersion }), [title, content, categoryIds, sourceVersion, attachments, version]);
  const localDraft = useLocalDraft({ userId: layout?.viewer.id || 0, kind: page.isEditing ? "edit-topic" : "new-topic", objectId: page.topicId, topicId: page.topicId, base, values });
  const [submitting, setSubmitting] = useState(false);
  const [validation, setValidation] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [pendingHref, setPendingHref] = useState("");
  const [confirmMainCategory, setConfirmMainCategory] = useState(false);
  const mainCategoryConfirmed = useRef(false);
  const leaveResolver = useRef<((allow: boolean) => void) | null>(null);
  const allowNavigation = useRef(false);
  const [initialMain] = useState(page.topic.categoryIds?.[0] || 0);
  const savedSnapshot = snapshot(base.title, base.content, base.categoryIds, base.sourceVersion);
  const currentSnapshot = snapshot(title, content, categoryIds, sourceVersion);
  const hasChanges = attachmentBusy || currentSnapshot !== savedSnapshot || JSON.stringify(attachments) !== JSON.stringify(base.attachments || []);
  const hasChangesRef = useRef(hasChanges);
  useLayoutEffect(() => { hasChangesRef.current = hasChanges; }, [hasChanges]);
  useEffect(() => { if (hasChanges) allowNavigation.current = false; }, [currentSnapshot, hasChanges]);
  const selected = useMemo(
    () =>
      page.categories.filter((category) => categoryIds.includes(category.id)),
    [categoryIds, page.categories],
  );
  const restricted = selected.find((category) => category.isRestricted);
  const limit = restricted ? 1 : 3;
  const mainCategory = page.categories.find(category => category.id === categoryIds[0]);
  const valid = Boolean(title.trim() && content.trim() && categoryIds.length);
  const canPublish =
    page.topic.topicStatus === 1 ||
    selected.every((category) => category.canCreate);
  const { ask, confirmation } = useConfirmation();
  const registerNavigationBlocker = dock ? undefined : runtime.registerNavigationBlocker;

  useEffect(() => {
    function beforeUnload(event: BeforeUnloadEvent) {
      if (!allowNavigation.current && hasChangesRef.current) {
        event.preventDefault();
        event.returnValue = "";
      }
    }
    window.addEventListener("beforeunload", beforeUnload);
    const removeLogout = registerLogoutGuard({
      check: () => !hasChangesRef.current || ask({
        title: t("localDraft.leave"), cancel: t("continueEditing"),
        confirm: t("leaveWithoutSaving"), destructive: true,
      }),
      onLogout: () => { allowNavigation.current = true; },
    });
    const remove = registerNavigationBlocker?.((href) => {
      if (allowNavigation.current || !hasChangesRef.current) return true;
      setPendingHref(href);
      return new Promise<boolean>((resolve) => {
        leaveResolver.current?.(false);
        leaveResolver.current = resolve;
      });
    });
    return () => {
      window.removeEventListener("beforeunload", beforeUnload);
      removeLogout();
      remove?.();
      leaveResolver.current?.(true);
    };
  }, [registerNavigationBlocker, ask, t]);

  function chooseCategory(category: PublishCategoryPayload) {
    setValidation(false);
    setCategoryIds((current) => {
      if (current.includes(category.id))
        return current.filter((id) => id !== category.id);
      if (!category.canCreate) return current;
      const currentRestricted = page.categories.some(
        (item) => current.includes(item.id) && item.isRestricted,
      );
      if (category.isRestricted || currentRestricted) return [category.id];
      return current.length >= 3 ? current : [...current, category.id];
    });
  }
  function categoryDisabled(category: PublishCategoryPayload) {
    if (categoryIds.includes(category.id)) return false;
    if (!category.canCreate) return true;
    return Boolean(
      (restricted && !category.isRestricted) ||
        (!category.isRestricted && categoryIds.length >= 3),
    );
  }
  function validate() {
    setValidation(true);
    return valid;
  }
  async function persist(status: 0 | 1, destination: string) {
    if (localDraft.recoveryPending) return false;
    if (submitting || attachmentBusy || !validate()) return false;
    if (status === 1 && !canPublish) {
      setError(t("noCreatePermission"));
      return false;
    }
    if (
      status === 1 &&
      page.topic.topicStatus === 1 &&
      initialMain !== categoryIds[0] &&
      !mainCategoryConfirmed.current
    ) {
      setConfirmMainCategory(true);
      return false;
    }
    setSubmitting(true);
    setError("");
    setMessage("");
    const submission = localDraft.writer?.capture(values);
    try {
      const result = await runtime.api.topics.writeReviewed({
        topicId, attachmentIds: attachments.map((file) => file.id), version,
        title: title.trim(),
        content: content.trim(),
        categoryId: categoryIds,
        topicStatus: status,
        sourceVersion,
      });
      setTopicId(result.id);
      if (status === 1 && result.moderationStatus === "rejected") {
        setVersion(result.version);
        setError(t("moderationRejected"));
        allowNavigation.current = false;
        return false;
      }
      const canonical = { ...values, version: result.version, content: result.content ?? content, sourceVersion: result.sourceVersion ?? sourceVersion };
      const unchanged = !submission || await localDraft.writer!.submitted(submission, canonical);
      setVersion(result.version);
      setBase(canonical);
      allowNavigation.current = unchanged;
      if (unchanged) setContent(canonical.content);
      setMessage(
        status === 0
          ? t("saveDraft")
          : t(page.isEditing ? "topicUpdated" : "topicPublished"),
      );
      if (destination && unchanged) {
        dock?.onClose();
        await runtime.navigate(destination.replace(":id", String(result.id)));
      }
      return unchanged;
    } catch (reason) {
      if (layout?.viewer.id && reason instanceof GooseClientError && (reason.status === 401 || reason.messageCode === "auth.required")) await clearAccountDrafts(draftOwner(layout.viewer.id));
      setError(
        serverError(
          reason,
          t(status === 0 ? "draftSaveFailed" : "saveFailed"),
        ),
      );
      return false;
    } finally {
      setSubmitting(false);
    }
  }
  function availableDraft(draft: LocalDraft) {
    return draft.categoryIds.every((id) => page.categories.some((category) => category.id === id && (category.canCreate || (page.isEditing && base.categoryIds.includes(id)))));
  }
  function restoreDraft(draft: LocalDraft) {
    if (attachmentBusy || submitting) return false;
    if (!availableDraft(draft)) return false;
    localDraft.restore(draft);
    setAttachments(draft.attachments ?? base.attachments ?? []); setVersion(draft.version ?? page.topic.version); setTitle(draft.title); setContent(draft.content); setCategoryIds(draft.categoryIds);
    return true;
  }
  function resolveLeave(allow: boolean) {
    leaveResolver.current?.(allow);
    leaveResolver.current = null;
    setPendingHref("");
    if (allow) {
      allowNavigation.current = true;
      dock?.onClose();
    }
  }
  async function saveBeforeLeave() {
    if (!(await persist(0, ""))) return;
    resolveLeave(true);
  }

  const titleInput = (
    <Input
      id="topic-title"
      value={title}
      onChange={(event) => {
        setTitle(event.target.value);
        setValidation(false);
      }}
      aria-invalid={validation && !title.trim()}
      aria-label={t("fields.title")}
      className={dock ? "h-14 rounded-none border-0 border-b bg-transparent px-1 text-xl font-semibold shadow-none focus-visible:border-primary focus-visible:ring-0 md:text-xl dark:bg-transparent" : "h-11 text-lg font-semibold"}
      placeholder={t("titlePlaceholder")}
    />
  );
  const categories = (
    <FieldSet data-invalid={validation && !categoryIds.length}>
      <FieldLegend variant="label">{t("fields.category")}</FieldLegend>
      <FieldDescription>
        {categoryIds[0]
          ? t("mainCategoryHint", {
              category: mainCategory?.name || "",
            })
          : t("maxCategories")}
        {mainCategory?.isQuestion && <> {t("questionCategoryHint")}</>}
      </FieldDescription>
      <div className="flex flex-wrap gap-2">
        {page.categories.map((category) => {
          const isSelected = categoryIds.includes(category.id);
          const isMain = categoryIds[0] === category.id;
          return (
            <Button
              key={category.id}
              type="button"
              variant={
                isMain
                  ? "default"
                  : isSelected
                    ? "secondary"
                    : "outline"
              }
              className={cn(
                isSelected &&
                  !isMain &&
                  "border-primary/50 bg-primary/10 text-primary hover:bg-primary/15",
              )}
              disabled={categoryDisabled(category)}
              aria-pressed={isSelected}
              title={
                isMain
                  ? t("mainCategoryHint", { category: category.name })
                  : category.isRestricted
                    ? t("restrictedCategorySingleHint")
                    : undefined
              }
              onClick={() => chooseCategory(category)}
            >
              <span
                className="size-2 rounded-sm"
                style={{ backgroundColor: category.color }}
              />
              {category.name}
              {isMain ? (
                <>
                  <Crown data-icon="inline-end" aria-hidden="true" />
                  <span className="sr-only">
                    {t("mainCategoryBadge")}
                  </span>
                </>
              ) : null}
              {isSelected && !isMain ? (
                <Check data-icon="inline-end" aria-hidden="true" />
              ) : null}
              {category.isRestricted ? <Lock /> : null}
            </Button>
          );
        })}
      </div>
      <FieldError>
        {validation && !categoryIds.length
          ? t("validation.categoryRequired")
          : null}
      </FieldError>
    </FieldSet>
  );
  const saveLabel = submitting ? t("saving") : t("saveDraft");
  const publishLabel = submitting ? t("saving") : t(page.isEditing ? "updateTopic" : "publishTopic");
  const publishProps = {
    disabled: attachmentBusy || submitting || localDraft.recoveryPending || !canPublish,
    onClick: () => void persist(1, "/p/post/:id"),
  };
  const actions = (
    <>
      <Button
        type="button"
        variant={dock ? "ghost" : "outline"}
        title={dock ? saveLabel : undefined}
        disabled={attachmentBusy || submitting || localDraft.recoveryPending}
        onClick={() => void persist(0, "/drafts")}
      >
        {submitting ? <Spinner data-icon="inline-start" /> : dock && <Save />}
        {dock ? <span className="max-sm:sr-only">{saveLabel}</span> : saveLabel}
      </Button>
      <Button
        type="button"
        title={dock ? publishLabel : undefined}
        className={dock ? "max-sm:hidden" : undefined}
        {...publishProps}
      >
        <Send data-icon="inline-start" />
        {publishLabel}
      </Button>
    </>
  );
  const editor = (
    <MarkdownComposer
      attachmentEditor={{ files: attachments, onChange: setAttachments, onBusy: setFileBusy, disabled: submitting }}
      onImageBusy={setImageBusy}
      submitting={submitting}
      toolbarPlacement={dock ? "bottom" : "top"}
      minHeight={dock ? expanded ? "min-h-[55dvh]" : "min-h-[min(35dvh,18rem)] max-sm:min-h-[48dvh]" : undefined}
      actions={dock ? actions : undefined}
      editBase={page.isEditing ? page.topic : undefined}
      value={content}
      sourceVersion={sourceVersion}
      onChange={(value) => {
        setContent(value);
        setValidation(false);
      }}
    />
  );
  const draftPanel = (
    <LocalDraftPanel onDismiss={dock?.onClose} dirty={hasChanges} compact={Boolean(dock)} status={localDraft.status} candidates={localDraft.candidates} onRestore={restoreDraft} onDiscard={localDraft.discard} onRetry={localDraft.retry} available={availableDraft} conflicts={(draft) => draft.sourceFingerprint !== draftFingerprint(base)} />
  );
  const leaveDialog = confirmation || (
    <Dialog
      open={Boolean(pendingHref)}
      onOpenChange={(open) => {
        if (!open && !submitting) resolveLeave(false);
      }}
    >
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>{t("leaveTitle")}</DialogTitle>
          <DialogDescription>{t("leaveDescription")}</DialogDescription>
        </DialogHeader>
        {!valid ? (
          <Alert>
            <AlertDescription>{t("draftRequirement")}</AlertDescription>
          </Alert>
        ) : null}
        <DialogFooter>
          <Button variant="ghost" disabled={submitting} onClick={() => resolveLeave(false)}>
            {t("continueEditing")}
          </Button>
          <Button variant="outline" disabled={submitting} onClick={() => resolveLeave(true)}>
            {t("leaveWithoutSaving")}
          </Button>
          <Button
            disabled={!valid || submitting || attachmentBusy || localDraft.recoveryPending}
            onClick={() => void saveBeforeLeave()}
          >
            {submitting ? <Spinner data-icon="inline-start" /> : null}
            {t("saveDraft")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );

  if (dock && layout) {
    const problem = error || (validation && categoryIds.length > 0 && !valid ? t("validation.requiredFields") : "");
    return (
      <>
        <ComposerWindow
          publishing
          open={!dock.hidden}
          viewer={layout.viewer}
          title={t("createTitle")}
          subtitle={dock.minimized ? title || mainCategory?.name : undefined}
          heading={<CategoryPicker
            categories={page.categories}
            ids={categoryIds}
            invalid={validation && !categoryIds.length}
            disabled={categoryDisabled}
            onChoose={chooseCategory}
            onPromote={id => setCategoryIds(current => [id, ...current.filter(other => other !== id)])}
          />}
          mobileAction={<Button size="sm" className="sm:hidden" aria-label={publishLabel} {...publishProps}>
            {submitting ? <Spinner /> : t("publishShort")}
          </Button>}
          draftPanel={draftPanel}
          minimized={dock.minimized}
          expanded={expanded}
          busy={submitting || attachmentBusy}
          onMinimize={dock.onMinimize}
          onExpand={() => setExpanded(value => !value)}
          onClose={() => hasChanges ? setPendingHref("close") : dock.onClose()}
        >
          <div className="shrink-0 px-3 sm:px-5">{titleInput}</div>
          {problem && <div role="alert" className="px-4 pt-2 text-sm text-destructive">{problem}</div>}
          <div className="min-h-0 flex-1">{editor}</div>
        </ComposerWindow>
        {leaveDialog}
      </>
    );
  }

  return (
    <main className="min-w-0 pb-8">
      <PageHeader
        title={t(page.isEditing ? "editTitle" : "createTitle")}
        description={t("subtitle")}
        divided={false}
      />
      <div className="grid gap-0 lg:gap-3 xl:grid-cols-[minmax(0,1fr)_280px]">
        <SitePanel className="p-4 lg:p-5">
          <FieldGroup>
            <Field data-invalid={validation && !title.trim()}>
              <FieldLabel htmlFor="topic-title">{t("fields.title")}</FieldLabel>
              {titleInput}
              <FieldError>
                {validation && !title.trim()
                  ? t("validation.requiredFields")
                  : null}
              </FieldError>
            </Field>
            {categories}
            <Field data-invalid={validation && !content.trim()}>
              <FieldLabel>{t("fields.body")}</FieldLabel>
              {editor}
              <FieldError>
                {validation && !content.trim()
                  ? t("validation.requiredFields")
                  : null}
              </FieldError>
            </Field>
            {error ? (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            ) : null}
            {message ? (
              <Alert>
                <Check />
                <AlertDescription>{message}</AlertDescription>
              </Alert>
            ) : null}
            <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
              <Button asChild variant="ghost">
                <GooseLink href="/">{t("cancel")}</GooseLink>
              </Button>
              {actions}
            </div>
          </FieldGroup>
        </SitePanel>
        <aside className="flex flex-col gap-0 lg:gap-3">
          <SitePanel className="p-4">
            <div className="flex items-center gap-2">
              <ListChecks />
              <h2 className="text-sm font-semibold">{t("checklist.title")}</h2>
            </div>
            <ul className="mt-3 flex flex-col gap-2 text-sm">
              <CheckItem
                label={t("fields.title")}
                done={Boolean(title.trim())}
                value={
                  title.trim() ? t("checklist.done") : t("checklist.pending")
                }
              />
              <CheckItem
                label={t("fields.category")}
                done={Boolean(categoryIds.length)}
                value={`${categoryIds.length}/${limit}`}
              />
              <CheckItem
                label={t("fields.body")}
                done={Boolean(content.trim())}
                value={t("checklist.characters", {
                  count: content.trim().length,
                })}
              />
            </ul>
          </SitePanel>
          {draftPanel}
          {selected.length ? (
            <SitePanel className="p-4">
              <h2 className="text-sm font-semibold">
                {t("selectedCategories")}
              </h2>
              <div className="mt-3 flex flex-wrap gap-2">
                {selected.map((category) => (
                  <Button
                    key={category.id}
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => chooseCategory(category)}
                  >
                    <span
                      className="size-2 rounded-sm"
                      style={{ backgroundColor: category.color }}
                    />
                    {category.name}
                    <X />
                  </Button>
                ))}
              </div>
            </SitePanel>
          ) : null}
        </aside>
      </div>
      {leaveDialog}
      <Dialog open={confirmMainCategory} onOpenChange={setConfirmMainCategory}>
        <DialogContent showCloseButton={false}>
          <DialogHeader>
            <DialogTitle>{t("mainCategoryChangeTitle")}</DialogTitle>
            <DialogDescription>
              {t("mainCategoryChangeDescription", {
                current:
                  page.categories.find(
                    (category) => category.id === initialMain,
                  )?.name || "",
                next: selected[0]?.name || "",
              })}
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setConfirmMainCategory(false)}
            >
              {t("cancel")}
            </Button>
            <Button
              onClick={() => {
                mainCategoryConfirmed.current = true;
                setConfirmMainCategory(false);
                requestAnimationFrame(() => void persist(1, "/p/post/:id"));
              }}
            >
              {t("confirmMainCategoryChange")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </main>
  );
}

function CheckItem({
  label,
  done,
  value,
}: {
  label: string;
  done: boolean;
  value: string;
}) {
  return (
    <li className="flex items-center justify-between gap-3">
      <span>{label}</span>
      <span className={done ? "text-success" : "text-muted-foreground"}>
        {value}
      </span>
    </li>
  );
}
function snapshot(title: string, content: string, categories: number[], sourceVersion: 0 | 1) {
  return JSON.stringify({
    title: title.trim(),
    content: content.trim(),
    categories,
    sourceVersion,
  });
}
