import { useState, useEffect, useCallback } from "react";
import { useLatestRequest } from "@gooseforum/runtime";
import { createPortal } from "react-dom";
import type {
  AvatarFrame,
  GooseAdminApi,
} from "@gooseforum/client";
import { AvatarFrameImage } from "@gooseforum/ui/components/avatar-frame";
import { Button } from "@gooseforum/ui/components/button";
import { Card, CardContent } from "@gooseforum/ui/components/card";
import { Field, FieldLabel } from "@gooseforum/ui/components/field";
import { FrameRecipients } from "./frame-recipients";
import { Input } from "@gooseforum/ui/components/input";
import { Switch } from "@gooseforum/ui/components/switch";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@gooseforum/ui/components/dialog";
import { toast } from "@gooseforum/ui/components/sonner";
import { Upload, Users } from "lucide-react";
import type { BadgeText } from "./badge-options";
import { errorMessage } from "../error-message";

type Props = { api: GooseAdminApi; text: BadgeText };

function Preview({ url, size }: { url: string; size: string }) {
  return (
    <span className={"relative shrink-0 " + size}>
      <img
        src="/static/pic/default-avatar.webp"
        className="size-full rounded-full object-cover"
        alt=""
      />
      <AvatarFrameImage url={url} animate />
    </span>
  );
}

export function FrameManager({
  api,
  text,
  canManage,
  actions,
}: { canManage: boolean; actions: HTMLDivElement | null } & Props) {
  const [frames, setFrames] = useState<AvatarFrame[]>([]);
  const [editing, setEditing] = useState(false);
  const [current, setCurrent] = useState<AvatarFrame>();
  const [busy, setBusy] = useState(false);
  const [name, setName] = useState("");
  const [image, setImage] = useState<{ url: string; svg?: string }>();
  const [error, setError] = useState("");
  const labels: Record<string, string> = {
    goose: text("goose"),
    crown: text("crown"),
    peek: text("peek"),
    comet: text("comet"),
  };
  const beginRequest = useLatestRequest();
  const load = useCallback(() => {
    const isCurrent = beginRequest();
    return api.assets.frames().then((items) => {
      if (!isCurrent()) return;
      setFrames(items);
      setError("");
    }).catch((e) => {
      if (isCurrent()) setError(errorMessage(e, text("loadFailed")));
    });
  }, [api, beginRequest, text]);
  useEffect(() => {
    void load();
  }, [load]);
  async function save(input: Partial<AvatarFrame> & { svg?: string }) {
    setBusy(true);
    try {
      await api.assets.saveFrame(input);
      setEditing(false);
      await load();
      toast.success(text("saved"));
    } catch (e) {
      toast.error(errorMessage(e, text("saveFailed")));
    } finally {
      setBusy(false);
    }
  }
  async function upload(file: File) {
    setBusy(true);
    try {
      if (file.type === "image/svg+xml" || /\.svg$/i.test(file.name)) {
        if (file.size > 256 * 1024) throw new Error(text("frameFile"));
        const svg = await file.text();
        const url = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg) + "#play";
        const preview = new Image();
        preview.src = url;
        await preview.decode().catch(() => { throw new Error(text("frameFile")); });
        if (!preview.naturalWidth || preview.naturalWidth !== preview.naturalHeight)
          throw new Error(text("frameFile"));
        setImage({ url, svg });
        return;
      }
      if (!["image/png", "image/webp"].includes(file.type))
        throw new Error(text("frameFile"));
      const bitmap = await createImageBitmap(file);
      const square = bitmap.width === bitmap.height;
      bitmap.close();
      if (!square) throw new Error(text("frameFile"));
      const result = await api.pages.uploadImage(file);
      if (!result.url) throw new Error(text("uploadFailed"));
      setImage({ url: result.url });
    } catch (e) {
      toast.error(errorMessage(e, text("uploadFailed")));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      {actions && createPortal(
        <Button
          size="sm"
          onClick={() => {
            setName("");
            setImage(undefined);
            setEditing(true);
          }}
        >
          <Upload />
          {text("uploadImage")}
        </Button>,
        actions,
      )}
      {error && <p role="alert">{error}</p>}
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,230px),1fr))] gap-3">
        {frames.map((f) => (
          <Card key={f.code} size="sm" className="justify-center">
            <CardContent className="flex min-h-18 items-center gap-4 pl-5">
              <Preview url={f.url} size="size-14" />
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="min-w-0 wrap-anywhere text-sm font-semibold">
                    {labels[f.code] || f.name}
                  </h3>
                  <Switch
                    aria-label={text("enabled") + " " + (labels[f.code] || f.name)}
                    checked={f.enabled}
                    disabled={busy}
                    onCheckedChange={(enabled) =>
                      void save({ code: f.code, enabled })
                    }
                  />
                </div>
                <Button
                  className="-ml-2 h-auto min-h-7 max-w-full whitespace-normal py-1"
                  variant="ghost"
                  size="sm"
                  disabled={!canManage}
                  onClick={() => setCurrent(f)}
                >
                  <Users />
                  {text("recipients")}
                </Button>
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
      {editing && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!busy) setEditing(open);
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{text("frames")}</DialogTitle>
            </DialogHeader>
            <Field>
              <FieldLabel htmlFor="frame-name">{text("frameName")}</FieldLabel>
              <Input
                id="frame-name"
                value={name}
                maxLength={80}
                onChange={(e) => setName(e.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="frame-file">{text("frameFile")}</FieldLabel>
              <Input
                id="frame-file"
                disabled={busy}
                type="file"
                accept="image/png,image/webp,image/svg+xml,.svg"
                onChange={(e) => {
                  setImage(undefined);
                  const file = e.target.files?.[0];
                  if (file) void upload(file);
                }}
              />
            </Field>
            {image && (
              <div className="flex items-center justify-center gap-6 pt-5 pb-3">
                <Preview url={image.url} size="size-16" />
                <Preview url={image.url} size="size-8" />
              </div>
            )}
            <Button
              disabled={busy || !image || !name.trim()}
              onClick={() => {
                if (!image) return;
                const source = image.svg ? { svg: image.svg } : { url: image.url };
                void save({ ...source, name, enabled: true });
              }}
            >
              {text("save")}
            </Button>
          </DialogContent>
        </Dialog>
      )}
      {current && canManage && (
        <FrameRecipients
          frame={current}
          title={labels[current.code] || current.name}
          api={api}
          text={text}
          close={() => setCurrent(undefined)}
        />
      )}
    </>
  );
}
