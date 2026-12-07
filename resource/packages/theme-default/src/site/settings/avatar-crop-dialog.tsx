import { useTranslation } from "react-i18next";
import { Button } from "@gooseforum/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@gooseforum/ui/components/dialog";
import { Spinner } from "@gooseforum/ui/components/spinner";
import type { AvatarCropController } from "./use-avatar-crop";

export function AvatarCropDialog({
  crop: { open, close, imageRef, sourceUrl, previewAspectRatio, previewUrl, cropError, uploading, ready, upload },
  cover = false,
}: {
  crop: AvatarCropController;
  cover?: boolean;
}) {
  const { t } = useTranslation("site.settings");
  return (
    <Dialog
      open={open}
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogContent
        showCloseButton={false}
        className="flex max-h-[calc(100dvh-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-[760px]"
      >
        <DialogHeader className="shrink-0 border-b px-5 py-3 text-left">
          <DialogTitle>{t(cover ? "coverCropTitle" : "avatar.cropTitle")}</DialogTitle>
          <DialogDescription>{t(cover ? "coverCropDescription" : "avatar.cropDescription")}</DialogDescription>
        </DialogHeader>
        <div className="grid min-h-0 flex-1 gap-4 overflow-y-auto p-4 md:grid-cols-[minmax(0,420px)_180px] md:items-start md:justify-center">
          <div className="avatar-crop-workspace aspect-square w-full max-w-[420px] justify-self-center overflow-hidden rounded-lg border bg-muted">
            <img
              ref={imageRef}
              src={sourceUrl}
              alt={t(cover ? "coverCropTitle" : "avatar.cropAlt")}
              className="block"
            />
          </div>
          <aside className="flex flex-col gap-3">
            <h3 className="text-sm font-semibold">{t("avatar.preview")}</h3>
            <div className={cover ? "w-full overflow-hidden rounded-md border bg-muted" : "size-32 overflow-hidden rounded-full border bg-muted"}
              style={cover ? { aspectRatio: previewAspectRatio } : undefined}>
              <img
                src={previewUrl || sourceUrl}
                alt={t(cover ? "coverCropTitle" : "avatar.previewAlt")}
                className="size-full object-cover"
              />
            </div>
            <p className="rounded-lg bg-muted p-3 text-sm leading-6 text-muted-foreground">
              {t(cover ? "coverCropTip" : "avatar.cropTip")}
            </p>
          </aside>
        </div>
        {cropError ? (
          <p className="border-t border-destructive/20 bg-destructive/10 px-5 py-3 text-sm text-destructive">
            {cropError}
          </p>
        ) : null}
        <DialogFooter className="shrink-0 flex-row flex-wrap justify-end border-t bg-muted/40 px-5 py-3">
          <Button type="button" variant="secondary" disabled={uploading} onClick={close}>
            {t("cancel")}
          </Button>
          <Button
            type="button"
            disabled={uploading || !ready}
            onClick={() => void upload()}
          >
            {uploading ? <Spinner data-icon="inline-start" /> : null}
            {uploading ? t("avatar.uploading") : t("avatar.confirmUpload")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
