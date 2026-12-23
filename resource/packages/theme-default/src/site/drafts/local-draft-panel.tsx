import { Check, FileClock, RotateCcw, Save } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@gooseforum/ui/components/dialog";
import { GooseLink, useGooseRuntime } from "@gooseforum/runtime";
import type { LocalDraft } from "@gooseforum/runtime/local-draft-store";
import type { DraftSaveStatus } from "./use-local-draft";

export function LocalDraftPanel({ status, candidates, onRestore, onDiscard, onRetry, available, conflicts, checking, failed, onRetryTarget, compact = false, dirty, onDismiss }: {
  status: DraftSaveStatus;
  candidates: LocalDraft[];
  onRestore(draft: LocalDraft): boolean;
  onDiscard(draft: LocalDraft): Promise<void>;
  onRetry(): void;
  available(draft: LocalDraft): boolean;
  conflicts(draft: LocalDraft): boolean;
  checking?(draft: LocalDraft): boolean;
  failed?(draft: LocalDraft): boolean;
  onRetryTarget?(): void;
  compact?: boolean;
  dirty: boolean;
  onDismiss?(): void;
}) {
  const { t } = useTranslation("site.publish");
  const { locale } = useGooseRuntime();
  const [discarding, setDiscarding] = useState(false);
  const draft = candidates[0];
  const [decision, setDecision] = useState<{ draft: LocalDraft; action: "replace" | "discard" }>();
  const action = decision?.draft === draft ? decision?.action : undefined;
  const replacing = dirty && action === "replace";
  const removing = action === "discard";
  const dismiss = !dirty && !discarding ? onDismiss : undefined;
  const saveFailed = status === "storage" || status === "capacity" || status === "attachments";
  const statusText = status === "idle" ? "" : t(`localDraft.${status}`);
  async function discard() {
    if (!draft || discarding) return;
    setDiscarding(true);
    try { await onDiscard(draft); } finally { setDiscarding(false); setDecision(undefined); }
  }
  return <>
    {statusText ? <div data-slot="local-draft-status" className={`flex shrink-0 items-center gap-1 text-xs ${compact ? "" : "flex-wrap px-4 py-2"}`}>
      {compact ? <span role="status" title={statusText} className={`flex size-7 items-center justify-center ${saveFailed ? "text-destructive" : "text-muted-foreground"}`}>
        {status === "saved" ? <Check className="size-4" /> : <Save className="size-4" />}
        <span className="sr-only">{statusText}</span>
      </span> : <span role="status" className={saveFailed ? "text-destructive" : "text-muted-foreground"}>{statusText}</span>}
      {saveFailed ? <Button size="icon-sm" variant="ghost" title={t("localDraft.retry")} aria-label={t("localDraft.retry")} onClick={onRetry}><RotateCcw /></Button> : null}
      {!compact && status === "capacity" ? <GooseLink className="text-primary underline" href="/drafts">{t("localDraft.manage")}</GooseLink> : null}
    </div> : null}
    <Dialog open={Boolean(draft)} onOpenChange={open => {
      if (open || discarding) return;
      if (action) setDecision(undefined);
      else dismiss?.();
    }}>
      <DialogContent showCloseButton={Boolean(dismiss) && !action} onInteractOutside={event => event.preventDefault()}
        onOpenAutoFocus={event => {
          event.preventDefault();
          (event.currentTarget as HTMLElement).focus();
        }}>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <FileClock className="size-5 shrink-0 text-primary" />{t("localDraft.recoveryTitle")}
          </DialogTitle>
          <DialogDescription className={replacing || removing ? undefined : "sr-only"}>
            {t(replacing ? "localDraft.confirmRestore" : "localDraft.recoveryDescription")}
          </DialogDescription>
        </DialogHeader>
        {draft && <>
          <div className="min-w-0 rounded-lg bg-muted/60 px-3 py-2.5 text-sm">
            <time className="block text-xs text-muted-foreground" dateTime={new Date(draft.updatedAt).toISOString()}>
              {new Intl.DateTimeFormat(locale, { dateStyle: "short", timeStyle: "short" }).format(draft.updatedAt)}
            </time>
            {available(draft) ? <p className="mt-1.5 line-clamp-3 wrap-anywhere leading-relaxed">{draft.title || draft.content.slice(0, 160)}</p>
              : checking?.(draft) ? <p role="status" className="mt-2 text-muted-foreground">{t("loadingMoreReplies", { ns: "site.topic" })}</p>
              : <p className="mt-2 text-destructive">{failed?.(draft) ? t("loadFailed", { ns: "site.topic" }) : t("localDraft.unavailable")}</p>}
          </div>
          {available(draft) && conflicts(draft) && !replacing && <p className="text-destructive">{t("localDraft.conflict")}</p>}
          {saveFailed && <p role="status" className="text-destructive">{statusText}</p>}
          <DialogFooter>
            {replacing || removing
              ? <Button variant="outline" disabled={discarding} onClick={() => setDecision(undefined)}>{t("cancel")}</Button>
              : <Button variant="ghost" className="text-muted-foreground hover:text-destructive" onClick={() => setDecision({ draft, action: "discard" })}>{t("localDraft.discard")}</Button>}
            {removing
              ? <Button variant="destructive" disabled={discarding} onClick={() => void discard()}>{t("localDraft.delete")}</Button>
              : failed?.(draft)
              ? <Button disabled={discarding} onClick={onRetryTarget}><RotateCcw />{t("localDraft.retry")}</Button>
              : <Button disabled={discarding || !available(draft)} onClick={() => {
                if (dirty && !replacing) setDecision({ draft, action: "replace" });
                else if (onRestore(draft)) setDecision(undefined);
              }}><RotateCcw />{t("localDraft.restore")}</Button>}
          </DialogFooter>
        </>}
      </DialogContent>
    </Dialog>
  </>;
}
