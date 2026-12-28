import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { BadgeMinus, Ban, Check, LockKeyhole } from "lucide-react";
import { useGooseRuntime } from "@gooseforum/runtime";
import type { SettingsPageProps, Wardrobe } from "@gooseforum/client";
import { AvatarDecoration } from "@gooseforum/ui/components/avatar";
import { Button } from "@gooseforum/ui/components/button";
import { toast } from "@gooseforum/ui/components/sonner";
import { ProfileAvatar } from "../users/profile-avatar";
import { updateFrame } from "../users/worn-frame";

import { ProfileBadge } from "../users/profile-badge";
import { cn } from "@gooseforum/ui/lib/utils";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@gooseforum/ui/components/tabs";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
const badgeChoiceClass =
  "flex h-16 w-15 shrink-0 flex-col items-center justify-center gap-1 rounded-md focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring";

export function FramePicker({
  user,
  savedBadge,
  onSaved,
  src,
  name,
}: {
  user: SettingsPageProps["user"];
  savedBadge: string;
  onSaved(code: string): void;
  src: string;
  name: string;
}) {
  const userId = user.id;
  const [wornCode, setWornCode] = useState(savedBadge);
  const badgeNotWearableId = useId();
  const badge = user.wearableBadges.find((b) => b.code === wornCode);
  const serverError = useServerErrorMessage();
  const { t } = useTranslation("site.settings");
  const { api } = useGooseRuntime();
  const [data, setData] = useState<Wardrobe>();
  const [failed, setFailed] = useState(false);
  const [choice, setChoice] = useState("");
  const [saved, setSaved] = useState("");
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    let active = true;
    api.users
      .frames?.()
      .then((result) => {
        if (!active) return;
        const current =
          result.grants.find(
            (g) => g.wearer && result.frames.some((f) => f.code === g.code),
          )?.code || "";
        setData(result);
        setSaved(current);
        setChoice(current);
      })
      .catch(() => {
        if (active) setFailed(true);
      });
    return () => {
      active = false;
    };
  }, [api, userId]);
  if (failed) return <p role="alert">{t("avatar.frameError")}</p>;
  if (!data) return null;
  const labels: Record<string, string> = {
    goose: t("avatar.goose"),
    sprout: t("avatar.sprout"),
    galaxy: t("avatar.galaxy"),
    laurel: t("avatar.laurel"),
    crown: t("avatar.crown"),
    aurora: t("avatar.aurora"),
    winter: t("avatar.winter"),
    festival: t("avatar.festival"),
  };
  const selected = data.frames.find((f) => f.code === choice);
  const owned = new Map(data.grants.map((g) => [g.code, g]));
  const grant = owned.get(choice);
  const locked = !!choice && (!selected || !grant);
  async function save() {
    setSaving(true);
    try {
      if (choice!==saved) {
        await api.users.wearFrame(grant?.id??0)
        updateFrame(userId, selected?{userId,url:selected.url,expiresAt:grant?.expiresAt}:undefined)
        setSaved(choice)
      }
      if (savedBadge!==wornCode){
        await api.users.wearBadge(wornCode)
        onSaved(wornCode)
      }
      toast.success(t("avatar.lookSaved"));
    } catch (e) {
      toast.error(serverError(e, t("errors.save")));
    } finally {
      setSaving(false);
    }
  }
  function preview(url: string | undefined, size: string, combined = false) {
    return (
      <span className={"relative inline-flex shrink-0 " + size}>
        <ProfileAvatar
          className="size-full"
          badge={combined ? badge : null}
          previewFrameUrl={url}
          compactBadge={size === "size-9"}
          src={src}
          name={name}
          userId={userId}
          framed={false}
        />
      </span>
    );
  }
  return (
    <AvatarDecoration.Provider value={null}>
      <section className="p-4 lg:p-5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold">{t("tabs.appearance")}</h2>
          <Button
            type="button"
            size="sm"
            disabled={
              saving || (choice === saved && wornCode === savedBadge) || locked
            }
            onClick={save}
          >
            {t("avatar.frameSave")}
          </Button>
        </div>
        <div className="my-3 text-center rounded-lg bg-muted/50 px-4 pb-5 pt-8">
          <div
            data-slot="look-preview"
            className="flex justify-center items-center gap-8 mb-4"
          >
            {preview(selected?.url, "size-20", true)}
            {preview(selected?.url, "size-9", true)}
          </div>
          <div className="h-14 overflow-auto text-sm break-words">
            <strong>
              {selected
                ? labels[selected.code] || selected.name
                : t("avatar.frameNone")}
              {badge ? " · " + badge.name : null}
            </strong>
            <div className="text-xs text-muted-foreground">
              {locked ? (
                t("avatar.frameLocked")
              ) : grant ? (
                <>
                  {new Date(grant.grantedAt).toLocaleDateString()} ·{" "}
                  {grant.expiresAt
                    ? t("avatar.until") +
                      " " +
                      new Date(grant.expiresAt).toLocaleString()
                    : t("avatar.forever")}
                  <p>{grant.reason}</p>
                </>
              ) : null}
            </div>
          </div>
        </div>
        <Tabs defaultValue="frames">
          <TabsList>
            <TabsTrigger value="frames">{t("avatar.frames")}</TabsTrigger>
            <TabsTrigger value="badges">{t("avatar.badges")}</TabsTrigger>
          </TabsList>
          <TabsContent value="frames">
            <div className="grid grid-cols-[repeat(auto-fit,minmax(86px,1fr))] gap-2">
              {[
                { code: "", name: t("avatar.frameNone"), url: "" },
                ...data.frames,
              ].map((f) => (
                <button
                  key={f.code}
                  type="button"
                  disabled={saving}
                  aria-pressed={choice === f.code}
                  onClick={() => setChoice(f.code)}
                  className="relative flex min-w-0 flex-col items-center gap-3 rounded-lg border px-1 pt-6 pb-2 text-xs break-words hover:bg-muted aria-pressed:border-primary aria-pressed:bg-primary/5"
                >
                  {preview(f.url, "size-11")}
                  <span className="max-w-full">{labels[f.code] || f.name}</span>
                  {f.code && !owned.has(f.code) ? (
                    <LockKeyhole
                      className="absolute top-1.5 right-1.5 size-3 text-muted-foreground"
                      aria-label={t("avatar.frameLocked")}
                    />
                  ) : saved === f.code ? (
                    <Check className="absolute top-1.5 right-1.5 size-4 text-primary" />
                  ) : null}
                </button>
              ))}
            </div>
          </TabsContent>
          <TabsContent value="badges">
            <span id={badgeNotWearableId} className="sr-only">
              {t("avatar.badgeNotWearable")}
            </span>
            <div className="-mx-1 flex gap-1 overflow-x-auto p-1">
              <button
                type="button"
                disabled={saving}
                aria-pressed={wornCode === ""}
                className={cn(
                  badgeChoiceClass,
                  "enabled:cursor-pointer enabled:hover:text-primary",
                )}
                onClick={() => setWornCode("")}
              >
                <span
                  aria-hidden="true"
                  className="relative grid size-10 place-items-center"
                >
                  <BadgeMinus
                    className="size-6 text-muted-foreground"
                    strokeWidth={1.75}
                  />
                  {wornCode === "" ? (
                    <span className="absolute -right-1 -bottom-0.5 grid size-4 place-items-center rounded-full bg-primary text-primary-foreground ring-2 ring-background">
                      <Check className="size-3" />
                    </span>
                  ) : null}
                </span>
                <span className="max-w-full truncate px-1 text-[10px]">
                  {t("avatar.noWornBadge")}
                </span>
              </button>
              {user.badges.map((badge) => {
                const selected = badge.isWearable && wornCode === badge.code;
                return (
                  <button
                    key={badge.code}
                    type="button"
                    disabled={saving}
                    aria-label={badge.name}
                    aria-pressed={selected}
                    aria-disabled={!badge.isWearable || undefined}
                    aria-describedby={
                      badge.isWearable ? undefined : badgeNotWearableId
                    }
                    title={
                      badge.isWearable
                        ? badge.description
                        : t("avatar.badgeNotWearable")
                    }
                    className={cn(
                      badgeChoiceClass,
                      badge.isWearable
                        ? "enabled:cursor-pointer enabled:hover:text-primary"
                        : "cursor-not-allowed",
                    )}
                    onClick={() => badge.isWearable && setWornCode(badge.code)}
                  >
                    <span className="relative flex">
                      <ProfileBadge badge={badge} compact />
                      {selected ? (
                        <span
                          aria-hidden="true"
                          className="absolute -right-1 -bottom-0.5 grid size-4 place-items-center rounded-full bg-primary text-primary-foreground ring-2 ring-background"
                        >
                          <Check className="size-3" />
                        </span>
                      ) : !badge.isWearable ? (
                        <span
                          aria-hidden="true"
                          className="absolute -right-1 -bottom-0.5 grid size-4 place-items-center rounded-full bg-background text-muted-foreground ring-1 ring-border"
                        >
                          <Ban className="size-3" />
                        </span>
                      ) : null}
                    </span>
                    <span className="max-w-full truncate px-1 text-[10px]">
                      {badge.name}
                    </span>
                  </button>
                );
              })}
            </div>
          </TabsContent>
        </Tabs>
      </section>
    </AvatarDecoration.Provider>
  );
}
