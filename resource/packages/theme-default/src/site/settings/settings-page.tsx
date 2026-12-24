import { runtimeText } from "@gooseforum/i18n";
import type { TFunction } from "i18next";
import { useCallback, useEffect, useId, useRef, useState } from "react";
import type {
  LayoutPayload,
  PrivacySettingsPayload,
  SaveUserInfoInput,
  SettingsPageProps,
} from "@gooseforum/client";
import {
  BadgeMinus,
  Ban,
  CalendarDays,
  Camera,
  Check,
  Image,
  Link as LinkIcon,
  List,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "@gooseforum/ui/components/sonner";
import { Alert, AlertDescription } from "@gooseforum/ui/components/alert";
import { Badge } from "@gooseforum/ui/components/badge";
import { Button } from "@gooseforum/ui/components/button";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@gooseforum/ui/components/tabs";
import { ProfileAvatar } from "../users/profile-avatar";
import { invalidateUserCard } from "../users/user-card-cache";
import { SitePanel } from "../layout/site-panel";
import { ProfileBadge } from "../users/profile-badge";
import { ProfileIdentity } from "../users/profile-identity";
import { SessionSettings } from "./settings-sessions";
import { AccountSettings } from "./settings-account";
import { MFASettings } from "./settings-mfa";
import { ConnectionsSettings } from "./settings-connections";
import { AgentTokenSettings } from "./settings-agent-tokens";
import { TrustProgressSection, useTrustProgress } from './settings-trust';
import { PrivacySettings } from "./settings-privacy";
import { SettingsSectionHeader } from "./settings-section-header";
import { readMode, saveMode } from "../topics/topic-list-mode";
import { ProfileSettings } from "./settings-profile";
import { AvatarCropDialog } from "./avatar-crop-dialog";
import { useAvatarCrop } from "./use-avatar-crop";
import { NavigationProgress } from "../../app/navigation-progress";
import { PageMFAContext,usePageMFA } from "./use-mfa-enabled";
import type {GooseSiteApi} from "@gooseforum/client";
import { useGooseRuntime,useLatestRequest } from "@gooseforum/runtime";
import { useServerErrorMessage } from "@gooseforum/runtime/i18n/server-error";
import { cn } from "@gooseforum/ui/lib/utils";

const badgeChoiceClass = "flex h-16 w-15 shrink-0 flex-col items-center justify-center gap-1 rounded-md focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring";

const tabKeys = [
  "profile",
  "account",
  "mfa",
  "sessions",
  "privacy",
  "notifications",
  "binding",
  "applications",
  "agent-tokens",
] as const;
type TabKey = (typeof tabKeys)[number];
type Users = GooseSiteApi["users"];
type TabData = {
  mail?: Awaited<ReturnType<Users["interactionMail"]>>;
  sessions?: Awaited<ReturnType<Users["authSessions"]>>;
  logs?: Awaited<ReturnType<Users["authLogs"]>>;
  bindings?: Awaited<ReturnType<Users["oauthBindings"]>>;
  grants?: Awaited<ReturnType<Users["oidcGrants"]>>;
  tokens?: Awaited<ReturnType<Users["agentTokens"]>>;
};

export function SettingsPageView({
  page,
  layout,
}: {
  page: SettingsPageProps;
  layout: LayoutPayload;
}) {
  const { t } = useTranslation("site.settings");
  const { t: userText } = useTranslation("site.user");
  const runtime = useGooseRuntime();
  const serverError = useServerErrorMessage();
  const [activeTab, setActiveTab] = useState<TabKey>(readTab);
  const mfa=usePageMFA();
  const [tabData,setTabData]=useState<TabData>({});
  const [pendingTab,setPendingTab]=useState<TabKey>();
  const requested=useRef<TabKey|undefined>(undefined);
  const beginNavigation=useLatestRequest();
  const [privacy, setPrivacy] = useState(page.privacy);
  const privacyBusy = useRef(false);
  const [savingPrivacy, setSavingPrivacy] = useState(false);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const [cover, setCover] = useState(page.user.profileCoverUrl || "");
  const [removingCover, setRemovingCover] = useState(false);
  const trustProgress = useTrustProgress();
  const canSetCover = trustProgress.data?.limits?.allowProfileCover === true &&
    (!trustProgress.data.restrictionStatus || trustProgress.data.restrictionStatus === "normal");
  const [profile, setProfile] = useState<SaveUserInfoInput>(() => ({
    nickname: page.user.nickname || "",
    locale: page.user.locale || runtime.locale,
    bio: page.user.bio || "",
    signature: page.user.signature || "",
    websiteName: page.user.websiteName || "",
    website: page.user.website || "",
    externalInformation: buildExternalInformation(page),
  }));
  const [username, setUsername] = useState(page.user.username);
  const [email, setEmail] = useState(page.user.email);
  const presets = page.avatarPresets ?? [];
  const [currentPreset, setCurrentPreset] = useState(page.currentPresetFile || "");
  const [draftFile, setDraftFile] = useState(currentPreset);
  const draft = presets.find(preset => preset.file === draftFile);
  const [savingPreset, setSavingPreset] = useState(false);
  const [wornCode, setWornCode] = useState(page.user.wornBadgeCode || "");
  const [savingBadge, setSavingBadge] = useState(false);
  const badgeNotWearableId = useId();
  useEffect(() => {
    if (!status) return;
    const timer = window.setTimeout(() => setStatus(""), 3000);
    return () => window.clearTimeout(timer);
  }, [status]);

  const showStatus = useCallback((message: string) => {
    setError("");
    setStatus(message);
  }, []);

  const showError = useCallback((message: string) => {
    setStatus("");
    setError(message);
  }, []);

  const crop = useAvatarCrop({
    initialUrl: page.user.avatarUrl,
    onSuccess() {
      setDraftFile("");
      setCurrentPreset("");
      showStatus(t("status.avatarSaved"));
    },
    onError: showError,
  });

  const coverCrop = useAvatarCrop({
    initialUrl: cover,
    onSuccess(url) {
      setCover(url);
      invalidateUserCard(layout.viewer.id);
      showStatus(t("status.coverSaved"));
    },
    onError: showError,
    async coverUpload(file) {
      const url = await runtime.api.uploads.image(file);
      await runtime.api.users.saveCover(url);
      return url;
    },
  });

  async function changeTab(tab: TabKey) {
    if (requested.current === tab) return;
    const current = beginNavigation();
    requested.current = tab === activeTab ? undefined : tab;
    setPendingTab(requested.current);
    if (tab === activeTab) return;

    const users = runtime.api.users;
    const data: TabData = {};
    const href = window.location.href;
    const load = async <T,>(request: Promise<T>, fallback: string) => {
      try {
        return await request;
      } catch (reason) {
        throw new Error(serverError(reason, fallback));
      }
    };
    try {
      const tasks: Promise<unknown>[] = [];
      // Only this tab displays the remaining recovery codes, which may have changed.
      if (tab === "mfa" && mfa.status?.enabled) mfa.invalidate();
      if (tab !== "notifications" && tab !== "privacy" && tab !== "applications" && tab !== "sessions" && !mfa.status) {
        tasks.push(load(mfa.load(), t("mfa.statusFailed")));
      }
      switch (tab) {
        case "account":
          if (trustProgress.loading) tasks.push(trustProgress.pending.current);
          break;
        case "sessions":
          tasks.push(
            load(users.authSessions(), t("account.sessionsLoadFailed")).then((rows) => (data.sessions = rows)),
            load(users.authLogs({ cursor: 0, pageSize: 20, result: "", method: "" }), t("authLogs.error")).then((rows) => (data.logs = rows)),
          );
          break;
        case "notifications":
          tasks.push(load(users.interactionMail(), userText("loadFailed")).then((mail) => (data.mail = mail)));
          break;
        case "binding":
          tasks.push(load(users.oauthBindings(), t("errors.bindings")).then((rows) => (data.bindings = rows)));
          break;
        case "applications":
          tasks.push(load(users.oidcGrants(), t("errors.applications")).then((rows) => (data.grants = rows)));
          break;
        case "agent-tokens":
          tasks.push(load(users.agentTokens(), t("agentTokens.failed")).then((rows) => (data.tokens = rows)));
          break;
      }
      if (tasks.length) await Promise.all(tasks);
    } catch (reason) {
      if (current() && href === window.location.href && reason instanceof Error)
        showError(reason.message);
      return;
    } finally {
      if (current()) {
        requested.current = undefined;
        setPendingTab(undefined);
      }
    }
    if (!current() || href !== window.location.href) return;
    setError("");
    setStatus("");
    setTabData(data);
    setActiveTab(tab);
    const url = new URL(window.location.href);
    if (tab === "profile") url.searchParams.delete("tab");
    else url.searchParams.set("tab", tab);
    window.history.replaceState(window.history.state, "", url);
  }

  async function savePrivacy(key: keyof PrivacySettingsPayload, checked: boolean) {
    if (privacyBusy.current) return;
    privacyBusy.current = true;
    setSavingPrivacy(true);
    const next = { ...privacy, [key]: checked };
    try {
      await runtime.api.users.savePrivacy(next);
      setPrivacy(next);
      toast.success(t("status.privacySaved"));
    } catch (reason) {
      toast.error(serverError(reason, t("errors.privacy")));
    } finally {
      privacyBusy.current = false;
      setSavingPrivacy(false);
    }
  }

  async function applyPreset() {
    if (savingPreset || !draft || draft.file === currentPreset) return;
    setSavingPreset(true);
    try {
      const result = await runtime.api.users.savePresetAvatar(draft.file);
      const url = result.avatarUrl || draft.url;
      crop.setAvatarUrl(url);
      setCurrentPreset(draft.file);
      showStatus(t("status.avatarSaved"));
    } catch (reason) {
      showError(serverError(reason, t("errors.avatar")));
    } finally {
      setSavingPreset(false);
    }
  }

  async function applyBadge() {
    setSavingBadge(true);
    try {
      await runtime.api.users.wearBadge(wornCode);
      toast.success(t("status.badgeSaved"));
    } catch (reason) {
      toast.error(serverError(reason, t("errors.badge")));
    } finally {
      setSavingBadge(false);
    }
  }

  const wornBadge =
    page.user.wearableBadges.find((badge) => badge.code === wornCode) || null;
  const displayName = profile.nickname.trim() || username;
  return (
    <main className="min-w-0 pb-8">
      <SitePanel clip>
        <div
          data-slot="profile-cover"
          className="relative h-36 border-b bg-muted bg-cover bg-center lg:h-48"
          style={{
            backgroundImage: cover
              ? `url(${JSON.stringify(cover)}), ${defaultCover}`
              : defaultCover,
          }}
        >
          {canSetCover && runtime.api.users.saveCover ? (
            <div className="absolute right-2 top-2">
              <div className="flex gap-2">
                {cover ? <Button type="button" variant="secondary" size="sm" disabled={removingCover} onClick={async () => {
                  setRemovingCover(true);
                  try {
                    await runtime.api.users.saveCover("");
                    setCover("");
                    invalidateUserCard(layout.viewer.id);
                    showStatus(t("status.coverSaved"));
                  } catch (reason) { showError(serverError(reason, t("errors.cover"))); } finally { setRemovingCover(false); }
                }}>{t("coverRemove")}</Button> : null}
                <Button type="button" variant="secondary" size="sm" className="border border-background/40 bg-background/80 shadow-sm backdrop-blur-sm hover:bg-background/95" disabled={removingCover} onClick={coverCrop.choose}>
                  <Image data-icon="inline-start" />{t("cover")}
                </Button>
                <input ref={coverCrop.inputRef} type="file" accept="image/*" className="hidden" onChange={(event) => coverCrop.selectFile(event.target.files?.[0])} />
              </div>
            </div>
          ) : null}
        </div>
        <div className="px-4 pb-4 lg:px-5">
          <div className="flex flex-col gap-4 lg:flex-row lg:items-end">
            <div className="flex min-w-0 flex-1 gap-4">
              <button
                type="button"
                className="group relative isolate -mt-9 size-24 shrink-0 rounded-full outline-none focus-visible:ring-4 focus-visible:ring-primary/20 lg:-mt-10 lg:size-28"
                aria-label={t("avatar.change")}
                onClick={crop.choose}
              >
                <ProfileAvatar
                  userId={page.user.id}
                  src={draft && draft.file !== currentPreset ? draft.url : crop.avatarUrl}
                  name={displayName}
                  badge={wornBadge}
                  className="size-full isolation-auto"
                />
                <span className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-full bg-foreground/0 text-background transition group-hover:bg-foreground/25">
                  <Camera className="size-8 opacity-0 drop-shadow-sm transition group-hover:opacity-100" />
                </span>
              </button>
              <input
                ref={crop.inputRef}
                type="file"
                accept="image/*"
                className="hidden"
                onChange={(event) => crop.selectFile(event.target.files?.[0])}
              />
              <ProfileIdentity
                displayName={displayName}
                username={username}
                description={profile.bio || profile.signature || t("emptyBio")}
                badges={<Badge variant="secondary">{t("editing")}</Badge>}
              />
            </div>
          </div>
          <Stats page={page} />
          <div className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-2 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1.5">
              <CalendarDays className="size-3.5" />
              {t("joinedAt", {
                date: new Date(page.stats.createdAt).toLocaleDateString(
                  runtime.locale,
                ),
              })}
            </span>
            {profile.website ? (
              <span className="inline-flex min-w-0 items-center gap-1.5">
                <LinkIcon className="size-3.5" />
                <span className="truncate">
                  {profile.websiteName || profile.website}
                </span>
              </span>
            ) : null}
          </div>
          {presets.length > 0 && (
            <section className="mt-4 border-t pt-3">
              <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h2 className="text-sm font-semibold">
                    {t("avatar.presetsTitle")}
                  </h2>
                  <p className="text-xs text-muted-foreground">{t("avatar.presetsDescription")}</p>
                </div>
                <div className="flex gap-2">
                  {draft && draft.file !== currentPreset ? (
                    <Button
                      size="sm"
                      disabled={savingPreset}
                      onClick={() => void applyPreset()}
                    >
                      <Check data-icon="inline-start" />
                      {t("avatar.applyPreset")}
                    </Button>
                  ) : null}
                  <Button size="sm" variant="outline" onClick={crop.choose}>
                    <Camera data-icon="inline-start" />
                    {t("avatar.uploadCustom")}
                  </Button>
                </div>
              </div>
              <div className="flex gap-1.5 overflow-x-auto pb-1">
                {presets.map(({ file, url }) => (
                  <button
                    key={file}
                    type="button"
                    disabled={savingPreset}
                    aria-label={t("avatar.selectPreset")}
                    aria-pressed={draftFile === file}
                    className={cn(
                      "relative size-11 shrink-0 overflow-hidden rounded-md border p-0.5",
                      draftFile === file &&
                        "border-primary ring-2 ring-primary/15",
                    )}
                    onClick={() => setDraftFile(file)}
                  >
                    <img
                      src={url}
                      loading="lazy"
                      decoding="async"
                      alt=""
                      className="size-full rounded object-cover"
                    />
                    {currentPreset === file ? (
                      <span className="absolute right-0.5 top-0.5 grid size-4 place-items-center rounded-full bg-primary text-primary-foreground">
                        <Check className="size-3" />
                      </span>
                    ) : null}
                  </button>
                ))}
              </div>
            </section>
          )}
          {page.user.badges.length ? (
            <section className="mt-4 border-t pt-3">
              <div className="mb-2 flex items-center justify-between gap-2">
                <div>
                  <h2 className="text-sm font-semibold">
                    {t("avatar.wornBadgeTitle")}
                  </h2>
                  <p className="text-xs text-muted-foreground">
                    {t("avatar.wornBadgeDescription")}
                  </p>
                </div>
                <Button
                  size="sm"
                  disabled={savingBadge}
                  onClick={() => void applyBadge()}
                >
                  <Check data-icon="inline-start" />
                  {t("avatar.applyWornBadge")}
                </Button>
              </div>
              <span id={badgeNotWearableId} className="sr-only">
                {t("avatar.badgeNotWearable")}
              </span>
              <div className="-mx-1 flex gap-1 overflow-x-auto p-1">
                <button
                  type="button"
                  disabled={savingBadge}
                  aria-pressed={wornCode === ""}
                  className={cn(badgeChoiceClass, "enabled:cursor-pointer enabled:hover:text-primary")}
                  onClick={() => setWornCode("")}
                >
                  <span aria-hidden="true" className="relative grid size-10 place-items-center">
                    <BadgeMinus className="size-6 text-muted-foreground" strokeWidth={1.75} />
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
                {page.user.badges.map((badge) => {
                  const selected = badge.isWearable && wornCode === badge.code;
                  return (
                    <button
                      key={badge.code}
                      type="button"
                      disabled={savingBadge}
                      aria-label={badge.name}
                      aria-pressed={selected}
                      aria-disabled={!badge.isWearable || undefined}
                      aria-describedby={badge.isWearable ? undefined : badgeNotWearableId}
                      title={badge.isWearable ? badge.description : t("avatar.badgeNotWearable")}
                      className={cn(
                        badgeChoiceClass,
                        badge.isWearable ? "enabled:cursor-pointer enabled:hover:text-primary" : "cursor-not-allowed",
                      )}
                      onClick={() => badge.isWearable && setWornCode(badge.code)}
                    >
                      <span className="relative flex">
                        <ProfileBadge badge={badge} compact />
                        {selected ? (
                          <span aria-hidden="true" className="absolute -right-1 -bottom-0.5 grid size-4 place-items-center rounded-full bg-primary text-primary-foreground ring-2 ring-background">
                            <Check className="size-3" />
                          </span>
                        ) : !badge.isWearable ? (
                          <span aria-hidden="true" className="absolute -right-1 -bottom-0.5 grid size-4 place-items-center rounded-full bg-background text-muted-foreground ring-1 ring-border">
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
            </section>
          ) : null}
        </div>

        {pendingTab && <NavigationProgress/>}
        <PageMFAContext.Provider value={mfa}>
        <Tabs
          value={activeTab}
          onValueChange={(value) => changeTab(value as TabKey)}
          className="gap-0"
        >
          <div className="border-y bg-muted/30 px-3">
            <TabsList
              variant="line"
              aria-label={t("tabsLabel")}
              className="-m-1 h-auto w-full justify-start gap-1 overflow-x-auto rounded-none bg-transparent p-1 group-data-horizontal/tabs:h-auto [--tabs-indicator-color:var(--primary)]"
            >
              {page.tabs.map((tab) => (
                <TabsTrigger
                  key={tab.key}
                  value={tab.key}
                  onClick={()=>{if(tab.key===activeTab && pendingTab) void changeTab(activeTab)}}
                  className="h-9 flex-none rounded-md border-0 px-3 text-sm font-semibold text-muted-foreground after:bg-primary group-data-horizontal/tabs:after:bottom-0 data-active:text-primary focus-visible:ring-2"
                >
                  {tabLabel(tab.key, tab.label, t)}
                </TabsTrigger>
              ))}
            </TabsList>
          </div>

          <div key={activeTab} aria-busy={Boolean(pendingTab)} className="min-h-[max(24rem,calc(100svh-8rem))]">
            {status || error ? (
              <Alert
                variant={error ? "destructive" : "default"}
                className="mx-4 mt-4 mb-3 w-auto lg:mx-5"
              >
                <AlertDescription>{error || status}</AlertDescription>
              </Alert>
            ) : null}
            <TabsContent value="profile">
              <ProfileSettings
                page={page}
                requiresEmailVerification={layout.viewer.requiresEmailVerification}
                profile={profile}
                username={username}
                email={email}
                setProfile={setProfile}
                setUsername={setUsername}
                setEmail={setEmail}
                showStatus={showStatus}
                showError={showError}
              />
              <BrowsingPreferences />
            </TabsContent>
            <TabsContent value="account">
              <TrustProgressSection progress={trustProgress} />
              <AccountSettings showError={showError} />
            </TabsContent>
            <TabsContent value="mfa">
              <MFASettings showError={showError} />
            </TabsContent>
            <TabsContent value="sessions">
              <SessionSettings initialSessions={tabData.sessions} initialLogs={tabData.logs} key={layout.viewer.id} showStatus={showStatus} showError={showError} />
            </TabsContent>
            <TabsContent value="notifications">
              {activeTab === "notifications" && <MailPreferences initial={tabData.mail} load={runtime.api.users.interactionMail} />}
            </TabsContent>
            <TabsContent value="privacy">
              <PrivacySettings settings={privacy} saving={savingPrivacy} onChange={savePrivacy} />
            </TabsContent>
            <TabsContent value="binding">
              <ConnectionsSettings
                section="binding" initialBindings={tabData.bindings}
                showStatus={showStatus}
                showError={showError}
              />
            </TabsContent>
            <TabsContent value="applications">
              <ConnectionsSettings
                section="applications" initialGrants={tabData.grants}
                showStatus={showStatus}
                showError={showError}
              />
            </TabsContent>
            <TabsContent value="agent-tokens"><AgentTokenSettings initialTokens={tabData.tokens} /></TabsContent>
          </div>
        </Tabs>
        </PageMFAContext.Provider>
      </SitePanel>
      <AvatarCropDialog crop={crop} />
      <AvatarCropDialog crop={coverCrop} cover avatar={crop.avatarUrl} />
    </main>
  );
}

function Stats({ page }: { page: SettingsPageProps }) {
  const { t } = useTranslation("site.user");
  const items = [
    ["topics", page.stats.topicCount],
    ["replies", page.stats.replyCount],
    ["likesReceived", page.stats.likeReceivedCount],
    ["likesGiven", page.stats.likeGivenCount],
    ["followers", page.stats.followerCount],
    ["following", page.stats.followingCount],
    ["bookmarks", page.stats.collectionCount],
  ] as const;
  return (
    <div className="mt-5 grid grid-cols-4 border-y py-3 lg:grid-cols-7 lg:py-4">
      {items.map(([key, value]) => (
        <div key={key} className="px-1 py-1 text-center lg:text-left">
          <div className="text-lg font-bold tabular-nums lg:text-xl">
            {value.toLocaleString()}
          </div>
          <div className="text-[11px] font-medium text-muted-foreground lg:text-xs">
            {t(`stats.${key}`)}
          </div>
        </div>
      ))}
    </div>
  );
}

function readTab(): TabKey {
  const key = new URL(window.location.href).searchParams.get("tab") as TabKey;
  return tabKeys.includes(key) ? key : "profile";
}

function buildExternalInformation(page: SettingsPageProps) {
  return Object.fromEntries(
    ["github", "twitter", "linkedIn", "weibo", "bilibili", "zhihu"].map(
      (key) => [
        key,
        { link: page.user.externalInformation?.[key]?.link || "" },
      ],
    ),
  );
}

function MailPreferences({ initial, load }: { initial?: TabData["mail"]; load: Users["interactionMail"] }) {
  const {t}=useTranslation("site.settings")
  const { t: userText } = useTranslation("site.user");
  const [data, setData] = useState(initial);
  const serverError=useServerErrorMessage()
  const [busy,setBusy]=useState(false)
  const [failed,setFailed]=useState(false)
  useEffect(() => {
    if (initial) return;
    let active = true;
    void load().then(
      value => { if (active) setData(value); },
      () => { if (active) setFailed(true); },
    );
    return () => { active = false; };
  }, [initial, load]);
  if (!data) return failed ? <p role="alert">{userText("loadFailed")}</p> : <NavigationProgress />;
  const types=data.types ?? data.allowed
  const enabled=data.enabled
  return <fieldset disabled={busy} className="grid max-w-xl gap-5 p-5 text-sm">
    <label className="flex items-center gap-3 font-semibold">
      <input type="checkbox" checked={enabled} disabled={!enabled&&!data.available} onChange={e=>{
        const next=e.target.checked
        const allowed=types.filter(k=>data.allowed.includes(k))
        setData({...data,enabled:next,types:next?allowed:types})
      }}/>
      {t("interaction.title")} {data.address}
    </label>
    {!data.available&&<p>{t("interaction.paused")}</p>}
    {(["comment","post_reply","mention"] as const).map(k=><label key={k} className="flex items-center gap-3">
      <input type="checkbox" checked={types.includes(k)} disabled={!enabled||!data.available||!data.allowed.includes(k)} onChange={e=>{
        const next=e.target.checked?[...types,k]:types.filter(v=>v!==k)
        setData({...data,types:next,enabled:next.length>0})
      }}/>{t(`interaction.${k}`)}
    </label>)}
    <p className="text-muted-foreground">{t("interaction.dailyUserLimit")}: {data.daily} · {t("interaction.minIntervalHours")}: {data.hours}</p>
    <Button className="w-fit" disabled={enabled && !types.length} onClick={async()=>{
      setBusy(true)
      try{setData(await load({enabled:data.enabled,revision:data.revision,types}));toast.success(t("status.privacySaved"))}
      catch(err){toast.error(serverError(err,t("errors.privacy")));void load().then(setData,()=>setFailed(true))}
      finally{setBusy(false)}
    }}>{t("interaction.apply")}</Button>
  </fieldset>
}

export function BrowsingPreferences() {
  const { t } = useTranslation("site.settings");
  const { t: home } = useTranslation("site.home");
  const [mode, setMode] = useState(readMode);

  return (
    <section className="border-t">
      <SettingsSectionHeader icon={List} title={t("browsing")} />
      <fieldset className="px-4 py-4 text-sm">
        <legend className="text-muted-foreground">{t("topicMode")}</legend>
        <div className="flex flex-wrap gap-4">
          {(["waterfall", "pagination"] as const).map((value) => (
            <label key={value} className="flex cursor-pointer items-center gap-2">
              <input
                type="radio"
                name="topic-list-mode"
                className="accent-primary"
                checked={mode === value}
                onChange={() => {
                  try {
                    saveMode(value);
                    setMode(value);
                  } catch {
                    toast.error(t("errors.save"));
                  }
                }}
              />
              {home(value)}
            </label>
          ))}
        </div>
      </fieldset>
    </section>
  );
}

function tabLabel(
  key: string,
  fallback: string | undefined,
  t: TFunction<"site.settings">,
) {
  if (key === "mfa") return t("mfa.title");
  if (key === "notifications") return t("interaction.title");
  if (key === "agent-tokens") return t("agentTokens.title");
  return key === "applications"
    ? t("tabs.applications")
    : runtimeText(t, `tabs.${key}`, { defaultValue: fallback || key });
}

const defaultCover =
  "linear-gradient(135deg, var(--muted) 0%, var(--gf-color-info-content) 52%, var(--muted) 100%)";
