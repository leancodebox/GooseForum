import { Send, X } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PostPayload, ViewerPayload, UserSearchHit } from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { ComposerWindow } from "../editor/composer-window";
import { MarkdownComposer, type OneboxEditBase } from "../editor/markdown-composer";

export function TopicComposer({
  open,
  minimized,
  expanded,
  content,
  sourceVersion,
  editBase,
  editing,
  target,
  viewer,
  topicTitle,
  mentionSuggestions,
  busy,
  submitDisabled = false,
  error,
  onContent,
  onSubmit,
  onClose,
  onMinimize,
  onExpand,
  onClearTarget,
  draftPanel,
}: {
  open: boolean;
  minimized: boolean;
  expanded: boolean;
  content: string;
  sourceVersion?: 0 | 1;
  editBase?: OneboxEditBase;
  editing: boolean;
  target?: PostPayload;
  viewer: ViewerPayload;
  topicTitle: string;
  mentionSuggestions?: UserSearchHit[];
  busy: boolean;
  submitDisabled?: boolean;
  error: string;
  onContent(value: string): void;
  onSubmit(): void;
  onClose(): void;
  onMinimize(): void;
  onExpand(): void;
  onClearTarget(): void;
  draftPanel?: ReactNode;
}) {
  const { t } = useTranslation("site.topic");
  const [imageBusy, setImageBusy] = useState(false);
  return (
    <ComposerWindow
      open={open}
      minimized={minimized}
      expanded={expanded}
      viewer={viewer}
      title={editing ? t("editOwnReply") : t("joinDiscussion")}
      subtitle={topicTitle}
      draftPanel={draftPanel}
      busy={busy || imageBusy}
      onClose={onClose}
      onMinimize={onMinimize}
      onExpand={onExpand}
    >
      {target ? (
        <div className="flex items-center gap-2 border-b bg-muted/50 px-4 py-2 text-xs">
          <span className="min-w-0 flex-1 truncate">
            {t("replyToPost", {
              user: target.author.username,
              no: target.postNo,
            })}
          </span>
          <Button
            variant="ghost"
            size="icon-xs"
            aria-label={t("close")}
            onClick={onClearTarget}
            disabled={busy}
          >
            <X />
          </Button>
        </div>
      ) : null}
      <div className="min-h-0 flex-1">
        <MarkdownComposer
          editBase={editBase}
          value={content}
          mentionSuggestions={mentionSuggestions}
          sourceVersion={sourceVersion}
          onChange={onContent}
          onImageBusy={setImageBusy}
          submitting={busy}
          minHeight={expanded ? "min-h-[45vh]" : "min-h-32"}
          toolbarPlacement="bottom"
          status={
            error ? (
              <p className="mt-2 text-sm text-destructive">{error}</p>
            ) : null
          }
          actions={
            <Button disabled={busy || imageBusy || submitDisabled} onClick={onSubmit}>
              {busy ? (
                <Spinner data-icon="inline-start" />
              ) : (
                <Send data-icon="inline-start" />
              )}
              <span className="max-sm:sr-only">{busy
                ? t("publishing")
                : editing
                  ? t("save")
                  : t("publishReply")}</span>
            </Button>
          }
        />
      </div>
    </ComposerWindow>
  );
}
