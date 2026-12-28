import { useState, useEffect, useCallback } from "react";
import type {
  AvatarFrame,
  FrameGrant,
  GooseAdminApi,
  UserSearchHit,
} from "@gooseforum/client";
import { AvatarFrameImage } from "@gooseforum/ui/components/avatar-frame";
import { Button } from "@gooseforum/ui/components/button";
import { Input } from "@gooseforum/ui/components/input";
import { Switch } from "@gooseforum/ui/components/switch";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@gooseforum/ui/components/dialog";
import { toast } from "@gooseforum/ui/components/sonner";
import { Search, Upload, Users } from "lucide-react";
import type { BadgeText } from "./badge-options";
import { errorMessage } from "../error-message";

type Props = { api: GooseAdminApi; text: BadgeText };

function Preview({ url }: { url: string }) {
  return (
    <div className="flex items-center justify-center gap-6 pt-5 pb-3">
      {["size-16", "size-8"].map((size) => (
        <span key={size} className={"relative " + size}>
          <img
            src="/static/pic/default-avatar.webp"
            className="size-full rounded-full object-cover"
            alt=""
          />
          <AvatarFrameImage url={url} />
        </span>
      ))}
    </div>
  );
}

export function FrameManager({
  api,
  text,
  canManage,
}: { canManage: boolean } & Props) {
  const [frames, setFrames] = useState<AvatarFrame[]>([]);
  const [editing, setEditing] = useState(false);
  const [current, setCurrent] = useState<AvatarFrame>();
  const [busy, setBusy] = useState(false);
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");
  const labels: Record<string, string> = {
    goose: text("goose"),
    sprout: text("sprout"),
    galaxy: text("galaxy"),
    laurel: text("laurel"),
    crown: text("crown"),
    aurora: text("aurora"),
    winter: text("winter"),
    festival: text("festival"),
  };
  const load = useCallback(async () => {
    try {
      setFrames(await api.assets.frames());
      setError("");
    } catch (e) {
      setError(errorMessage(e, text("loadFailed")));
    }
  }, [api, text]);
  useEffect(() => {
    void load();
  }, [load]);
  async function save(input: Partial<AvatarFrame>) {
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
      if (!["image/png", "image/webp"].includes(file.type))
        throw new Error(text("frameFile"));
      const bitmap = await createImageBitmap(file);
      const canvas = document.createElement("canvas");
      canvas.width = canvas.height = 32;
      const ctx = canvas.getContext("2d")!;
      ctx.drawImage(bitmap, 0, 0, 32, 32);
      const valid =
        bitmap.width === bitmap.height &&
        ctx.getImageData(16, 16, 1, 1).data[3] < 10;
      bitmap.close();
      if (!valid) throw new Error(text("frameFile"));
      const result = await api.pages.uploadImage(file);
      if (!result.url) throw new Error(text("uploadFailed"));
      setUrl(result.url);
    } catch (e) {
      toast.error(errorMessage(e, text("uploadFailed")));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div className="flex justify-end">
        <Button
          size="sm"
          onClick={() => {
            setName("");
            setUrl("");
            setEditing(true);
          }}
        >
          <Upload />
          {text("uploadImage")}
        </Button>
      </div>
      {error && <p role="alert">{error}</p>}
      <div className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,230px),1fr))] gap-3">
        {frames.map((f) => (
          <article key={f.code} className="rounded-lg border p-4">
            <div className="flex items-center justify-between gap-2">
              <h3 className="min-w-0 break-words text-sm font-semibold">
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
            <Preview url={f.url} />
            <Button
              className="mt-2 w-full"
              variant="outline"
              size="sm"
              disabled={!canManage}
              onClick={() => setCurrent(f)}
            >
              <Users />
              {text("recipients")}
            </Button>
          </article>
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
            <Input
              placeholder={text("frameName")}
              aria-label={text("frameName")}
              value={name}
              maxLength={80}
              onChange={(e) => setName(e.target.value)}
            />
            <label className="grid gap-2 text-sm">
              {text("frameFile")}
              <Input
                disabled={busy}
                type="file"
                accept="image/png,image/webp"
                onChange={(e) => {
                  setUrl("");
                  const file = e.target.files?.[0];
                  if (file) void upload(file);
                }}
              />
            </label>
            {url && <Preview url={url} />}
            <Button
              disabled={busy || !url || !name.trim()}
              onClick={() => void save({ url, name, enabled: true })}
            >
              {text("save")}
            </Button>
          </DialogContent>
        </Dialog>
      )}
      {current && canManage && (
        <Recipients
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

function Recipients({
  api,
  text,
  frame,
  title,
  close,
}: Props & { frame: AvatarFrame; title: string; close(): void }) {
  const [history, setHistory] = useState<FrameGrant[]>([]);
  const [more, setMore] = useState(false);
  const [query, setQuery] = useState("");
  const [hits, setHits] = useState<UserSearchHit[]>();
  const [userId, setUserId] = useState(0);
  const [reason, setReason] = useState("");
  const [mode, setMode] = useState("forever");
  const [until, setUntil] = useState("");
  const [busy, setBusy] = useState(false);
  const [revoke, setRevoke] = useState(0);
  const load = useCallback(
    async (before?: number) => {
      setBusy(true);
      try {
        const rows = await api.assets.frameHistory({
          code: frame.code,
          before,
        });
        setHistory((old) => (before ? [...old, ...rows] : rows));
        setMore(rows.length === 30);
      } catch (e) {
        toast.error(errorMessage(e, text("loadFailed")));
      } finally {
        setBusy(false);
      }
    },
    [api, frame.code, text],
  );
  useEffect(() => {
    void load();
  }, [load]);
  async function lookup() {
    setBusy(true);
    try {
      setHits(await api.users.lookup({ query: query.trim(), limit: 20 }));
    } catch (e) {
      toast.error(errorMessage(e, text("loadFailed")));
    } finally {
      setBusy(false);
    }
  }
  async function change(revokeId?: number) {
    setBusy(true);
    try {
      const expiry =
        mode === "frameDays"
          ? new Date(Date.now() + Number(until) * 86400000)
          : mode === "until"
            ? new Date(until)
            : undefined;
      await api.assets.frameGrant(
        revokeId
          ? { revokeId }
          : {
              userId,
              code: frame.code,
              reason,
              expiresAt: expiry?.toISOString(),
            },
      );
      setQuery("");
      setUserId(0);
      setHits(undefined);
      setReason("");
      setRevoke(0);
      setMode("forever");
      setUntil("");
      await load();
      toast.success(text("saved"));
    } catch (e) {
      toast.error(errorMessage(e, text("saveFailed")));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) close();
      }}
    >
      <DialogContent className="max-h-[85dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="break-words">
            {title} · {text("recipients")}
          </DialogTitle>
        </DialogHeader>
        {frame.enabled && (
          <fieldset disabled={busy} className="grid min-w-0 gap-3">
            <form
              className="flex gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                void lookup();
              }}
            >
              <Input
                value={query}
                aria-label={text("selectMember")}
                placeholder={text("memberSearchHint")}
                onChange={(e) => {
                  setHits(undefined);
                  setUserId(0);
                  setQuery(e.target.value);
                }}
              />
              <Button
                type="submit"
                disabled={!query.trim()}
                aria-label={text("selectMember")}
              >
                <Search />
              </Button>
            </form>
            {hits && (
              <div className="grid max-h-32 gap-1 overflow-y-auto">
                {!hits.length && text("noMatchingMembers")}
                {hits.map((u) => (
                  <Button
                    key={u.id}
                    variant={userId === Number(u.id) ? "secondary" : "ghost"}
                    onClick={() => setUserId(Number(u.id))}
                    aria-pressed={Number(u.id) === userId}
                  >
                    {u.username} #{u.id}
                  </Button>
                ))}
              </div>
            )}
            <Input
              aria-label={text("grantReason")}
              maxLength={255}
              placeholder={text("grantReason")}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
            <form
              className="flex flex-wrap gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                void change();
              }}
            >
              <select
                className="rounded-md border bg-background px-2 text-sm"
                aria-label={text("until")}
                value={mode}
                onChange={(e) => {
                  setMode(e.target.value);
                  setUntil("");
                }}
              >
                {(["forever", "frameDays", "until"] as const).map((k) => (
                  <option key={k} value={k}>
                    {text(k)}
                  </option>
                ))}
              </select>
              {mode !== "forever" && (
                <Input
                  className="min-w-0 flex-1 basis-36"
                  type={mode === "frameDays" ? "number" : "datetime-local"}
                  required
                  min={mode === "frameDays" ? 1 : undefined}
                  max={mode === "frameDays" ? 36500 : undefined}
                  value={until}
                  onChange={(e) => setUntil(e.target.value)}
                />
              )}
              <Button className="ml-auto" disabled={!userId} type="submit">
                {text("frameGrant")}
              </Button>
            </form>
          </fieldset>
        )}
        <div className="divide-y border-t text-sm">
          {history.map((g) => (
            <div
              key={g.id}
              className="flex flex-wrap items-center justify-between gap-2 py-3"
            >
              <div className="min-w-0 flex-1 break-words">
                <strong>#{g.userId}</strong> {g.reason}
                <p className="text-xs text-muted-foreground">
                  {text("grantedBy")} #{g.grantedBy} ·{" "}
                  {new Date(g.grantedAt).toLocaleString()}
                </p>
                <p className="text-xs text-muted-foreground">
                  {g.expiresAt
                    ? text("until") +
                      " " +
                      new Date(g.expiresAt).toLocaleString()
                    : text("forever")}
                </p>
              </div>
              {g.revokedAt ? (
                <span>
                  {text("frameRevoked")} #{g.revokedBy} ·{" "}
                  {new Date(g.revokedAt).toLocaleString()}
                </span>
              ) : g.expiresAt && Date.parse(g.expiresAt) <= Date.now() ? (
                text("frameExpired")
              ) : revoke === g.id ? (
                <>
                  <Button
                    disabled={busy}
                    variant="outline"
                    onClick={() => setRevoke(0)}
                  >
                    {text("cancel")}
                  </Button>
                  <Button
                    disabled={busy}
                    variant="destructive"
                    onClick={() => void change(g.id)}
                  >
                    {text("frameRevoke")}
                  </Button>
                </>
              ) : (
                <Button
                  disabled={busy}
                  variant="outline"
                  onClick={() => setRevoke(g.id)}
                >
                  {text("frameRevoke")}
                </Button>
              )}
            </div>
          ))}
        </div>
        {more && (
          <Button disabled={busy} onClick={() => void load(history.at(-1)?.id)}>
            {text("next")}
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}
