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
import {
  Minus,
  Plus,
  RotateCcw,
  RotateCw,
  RefreshCcw,
  Monitor,
  Smartphone,
  type LucideIcon,
} from "lucide-react";
import { Slider } from "@gooseforum/ui/components/slider";
import {
  Tooltip,
  TooltipProvider,
  TooltipTrigger,
  TooltipContent,
} from "@gooseforum/ui/components/tooltip";
import { maxZoom } from "./profile-crop";
import type { AvatarCropController } from "./use-avatar-crop";

export function AvatarCropDialog({
  crop,
  cover = false,
  avatar,
}: {
  crop: AvatarCropController;
  cover?: boolean;
  avatar?: string;
}) {
  const { t } = useTranslation("site.settings");
  function tool(
    label: string,
    Icon: LucideIcon,
    action: () => void,
    disabled = false,
  ) {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            disabled={disabled || !crop.ready || crop.uploading}
            aria-label={label}
            onClick={action}
          >
            <Icon />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{label}</TooltipContent>
      </Tooltip>
    );
  }
  return (
    <Dialog
      open={crop.open}
      onOpenChange={(open) => {
        if (!open) crop.close();
      }}
    >
      <DialogContent
        showCloseButton={false}
        className="flex max-h-[calc(100dvh-2rem)] flex-col gap-0 overflow-hidden p-0 sm:max-w-[680px] data-open:zoom-in-100 data-closed:zoom-out-100"
      >
        <DialogHeader className="shrink-0 border-b px-5 py-3 text-left">
          <DialogTitle>
            {t(cover ? "coverCropTitle" : "avatar.cropTitle")}
          </DialogTitle>
          <DialogDescription>
            {t(cover ? "coverCropDescription" : "avatar.cropDescription")}
          </DialogDescription>
        </DialogHeader>
        <div className="min-h-0 overflow-y-auto p-4">
          <div
            className={
              cover
                ? ""
                : "grid gap-4 sm:grid-cols-[minmax(0,1fr)_9rem] sm:items-center"
            }
          >
            <div className="min-w-0">
              <div
                className={`avatar-crop-workspace relative mx-auto w-full overflow-hidden rounded-lg bg-muted ${cover ? "aspect-[2/1]" : "aspect-square max-w-96"} ${crop.uploading ? "pointer-events-none" : ""}`}
              >
                <div className="absolute inset-0">
                  <img
                    ref={crop.imageRef}
                    src={crop.sourceUrl || undefined}
                    alt={t(cover ? "coverCropTitle" : "avatar.cropAlt")}
                    className="invisible absolute"
                  />
                </div>
                {!cover && (
                  <div
                    aria-hidden
                    className="pointer-events-none absolute inset-0 rounded-full border border-white/70 shadow-[0_0_0_500px_rgb(0_0_0/0.55)]"
                  />
                )}
                {!crop.ready && !crop.cropError && (
                  <Spinner className="absolute inset-0 m-auto" />
                )}
              </div>
              <TooltipProvider>
                <div className="mx-auto mt-3 flex max-w-md items-center gap-1">
                  {tool(
                    t("crop.minus"),
                    Minus,
                    () => crop.setZoom(crop.zoom - 0.25),
                    crop.zoom <= 1,
                  )}
                  <Slider
                    className="mx-1 min-w-0 flex-1"
                    aria-label={t("crop.zoom")}
                    min={1}
                    max={maxZoom}
                    step={0.01}
                    value={[crop.zoom]}
                    disabled={!crop.ready || crop.uploading}
                    onValueChange={([value]) => crop.setZoom(value)}
                  />
                  {tool(
                    t("crop.plus"),
                    Plus,
                    () => crop.setZoom(crop.zoom + 0.25),
                    crop.zoom >= maxZoom,
                  )}
                  <span className="mx-1 h-5 border-l" />
                  {tool(t("crop.left"), RotateCcw, () => crop.rotate(-1))}
                  {tool(t("crop.right"), RotateCw, () => crop.rotate(1))}
                  {tool(t("crop.reset"), RefreshCcw, crop.reset)}
                </div>
              </TooltipProvider>
            </div>
            <div
              ref={crop.previewRef}
              className={
                cover
                  ? "mt-4 grid grid-cols-[1.8fr_1fr] gap-3 border-t pt-3 pb-6 sm:pb-10"
                  : "flex items-center justify-center gap-3 sm:flex-col"
              }
            >
              {cover ? (
                [false, true].map((mobile) => {
                  const Icon = mobile ? Smartphone : Monitor;
                  return (
                    <div key={String(mobile)} className="min-w-0">
                      <div className="mb-2 flex items-center gap-1.5 text-xs text-muted-foreground">
                        <Icon className="size-3.5" />
                        {t(mobile ? "crop.mobile" : "crop.desktop")}
                      </div>
                      <div className="relative">
                        <div
                          className={`relative overflow-hidden rounded-md bg-muted ${mobile ? "aspect-[5/2]" : "aspect-[9/2]"}`}
                        >
                          <div
                            data-crop-preview=""
                            className="absolute top-1/2 w-full -translate-y-1/2"
                          />
                        </div>
                        <div
                          className={`absolute aspect-square overflow-hidden rounded-full bg-muted ring-2 ring-background ${mobile ? "top-3/4 left-[4%] w-[26%]" : "top-[79%] left-[2%] w-[13%]"}`}
                        >
                          {avatar && (
                            <img
                              src={avatar}
                              alt=""
                              className="size-full object-cover"
                            />
                          )}
                        </div>
                      </div>
                    </div>
                  );
                })
              ) : (
                <>
                  <span className="text-sm text-muted-foreground">
                    {t("avatar.preview")}
                  </span>
                  <div
                    data-crop-preview=""
                    className="size-16 overflow-hidden rounded-full bg-muted sm:size-28"
                  />
                </>
              )}
            </div>
          </div>
        </div>
        {crop.cropError ? (
          <p className="border-t border-destructive/20 bg-destructive/10 px-5 py-3 text-sm text-destructive">
            {crop.cropError}
          </p>
        ) : null}
        <DialogFooter className="shrink-0 flex-row flex-wrap justify-end border-t bg-muted/40 px-5 py-3">
          <Button
            type="button"
            variant="secondary"
            disabled={crop.uploading}
            onClick={crop.close}
          >
            {t("cancel")}
          </Button>
          <Button
            type="button"
            disabled={crop.uploading || !crop.ready}
            onClick={() => void crop.upload()}
          >
            {crop.uploading ? <Spinner data-icon="inline-start" /> : null}
            {crop.uploading ? t("avatar.uploading") : t("avatar.confirmUpload")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
