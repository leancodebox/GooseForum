import { useEffect, useRef, useState } from "react";
import type Cropper from "cropperjs";
import { Camera } from "lucide-react";
import type { GooseAdminApi, SiteSettings } from "@gooseforum/client";
import { Button } from "@gooseforum/ui/components/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "@gooseforum/ui/components/dialog";
import { Spinner } from "@gooseforum/ui/components/spinner";
import { toast } from "@gooseforum/ui/components/sonner";
import { errorMessage } from "../error-message";
import type { SettingsText } from "../settings-i18n";

const builtinIcon = "/static/pic/icon.webp";
const cropTemplate = '<cropper-canvas background style="height:100%;width:100%"><cropper-image scalable translatable></cropper-image><cropper-handle action="move" plain></cropper-handle><cropper-selection aspect-ratio="1" initial-coverage="0.8" movable resizable outlined><cropper-grid covered></cropper-grid><cropper-handle action="move" plain></cropper-handle><cropper-handle action="se-resize"></cropper-handle></cropper-selection></cropper-canvas>';

export function SiteIconField({ form, text, api, disabled, onBusy, onChange }: {
  form: SiteSettings; text: SettingsText; api: GooseAdminApi; disabled: boolean;
  onBusy(busy: boolean): void;
  onChange(change: Pick<SiteSettings, "siteIcon" | "siteLogo">): void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const cropper = useRef<Cropper | null>(null);
  const [source, setSource] = useState("");
  const [image, setImage] = useState<HTMLImageElement | null>(null);
  const [ready, setReady] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [failed, setFailed] = useState(false);
  const preview = form.siteIcon?.large || form.siteLogo || builtinIcon;
  useEffect(() => () => { if (source) URL.revokeObjectURL(source); }, [source]);
  useEffect(() => {
    if (!image || !source) return;
    let active = true;
    void import("cropperjs").then(async ({ default: ImageCropper }) => {
      if (!active) return;
      const editor = new ImageCropper(image, { template: cropTemplate });
      cropper.current = editor;
      await editor.getCropperImage()?.$ready();
      if (active) setReady(true);
    }).catch(() => { if (active) setFailed(true); });
    return () => { active = false; cropper.current?.destroy(); cropper.current = null; };
  }, [image, source]);

  async function apply() {
    const selection = cropper.current?.getCropperSelection();
    if (!selection || uploading) return;
    setUploading(true);
    onBusy(true);
    try {
      const canvas = await selection.$toCanvas({ width: 512, height: 512 });
      async function upload(size: number) {
        const resized = document.createElement("canvas");
        resized.width = resized.height = size;
        const ctx = resized.getContext("2d");
        if (!ctx) throw new Error(text("saveFailed"));
        ctx.imageSmoothingQuality = "high";
        ctx.drawImage(canvas, 0, 0, size, size);
        const blob = await new Promise<Blob | null>(resolve => resized.toBlob(resolve, "image/png"));
        if (!blob) throw new Error(text("saveFailed"));
        const { url } = await api.pages.uploadImage(new File([blob], `site-icon-${size}.png`, { type: "image/png" }));
        if (!url) throw new Error(text("saveFailed"));
        return url;
      }
      const siteIcon = { favicon: await upload(32), touch: await upload(180), small: await upload(192), large: await upload(512) };
      onChange({ siteIcon, siteLogo: siteIcon.large });
      setSource("");
    } catch (reason) {
      toast.error(errorMessage(reason, text("saveFailed")));
    } finally {
      onBusy(false);
      setUploading(false);
    }
  }

  return <div className="flex items-center gap-3">
    <button type="button" disabled={disabled} aria-label={text("upload") + " · " + text("siteIcon")} onClick={() => input.current?.click()}
      className="relative size-20 cursor-pointer rounded-xl border bg-muted p-1 focus-visible:ring-2 focus-visible:ring-ring">
      <img src={preview} alt="" className="size-full rounded-lg object-contain" />
      <span className="absolute right-0 bottom-0 rounded-full border bg-background p-1"><Camera className="size-4" /></span>
    </button>
    <input hidden ref={input} type="file" accept="image/*" onChange={e => {
      const file = e.target.files?.[0];
      e.target.value = "";
      if (file) { setReady(false); setFailed(false); setSource(URL.createObjectURL(file)); }
    }} />
    {preview !== builtinIcon && <Button type="button" variant="ghost" size="sm" disabled={disabled} onClick={() => onChange({ siteLogo: builtinIcon, siteIcon: undefined })}>{text("restoreIcon")}</Button>}
    <Dialog open={Boolean(source)} onOpenChange={open => { if (!open && !uploading) setSource(""); }}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{text("siteIcon")}</DialogTitle>
        <div className="relative mx-auto aspect-square w-full max-w-80 overflow-hidden bg-muted">
          {source && <img ref={setImage} src={source} alt={text("siteIcon")} />}
        </div>
        {failed && <p role="alert">{text("loadFailed")}</p>}
        <DialogFooter>
          <Button type="button" variant="outline" disabled={uploading} onClick={() => setSource("")}>{text("cancel")}</Button>
          <Button type="button" disabled={!ready || uploading} onClick={() => void apply()}>{uploading && <Spinner />}{text("upload")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>;
}
